package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ── /mediainfo ─────────────────────────────────────────────────────────────────
// Same flow as the Python bot: run mediainfo on the first bytes of the file, publish the result as a
// Telegraph (graph.org) page and send the link. The page and the messages are removed after 5 minutes.

const (
	miHead      = 10 << 20
	miExpire    = 5 * time.Minute
	miAuthor    = "Goutham Josh"
	miAuthorURL = "https://t.me/im_goutham_josh"
)

var miSections = []struct{ name, emoji string }{
	{"General", "🗒"}, {"Video", "🎞"}, {"Audio", "🔊"}, {"Text", "🔠"}, {"Menu", "🗃"},
}

func (a *App) cmdMediaInfo(m *Msg, args string) {
	usage := "<b>Usage:</b>\n• Reply to a media file: <code>/mi</code>\n• Pass a direct URL: <code>/mi https://…/file.mkv</code>"
	if _, err := exec.LookPath("mediainfo"); err != nil {
		a.reply(m, "mediainfo is not installed on this server.")
		return
	}
	link := strings.TrimSpace(args)
	var rep *RepliedMsg
	if link == "" {
		rep = a.T.Replied(m.ChatID, m.ReplyToID)
		if rep != nil && rep.Doc == nil && rep.Raw != nil {
			if t := strings.TrimSpace(rep.Raw.Message); strings.HasPrefix(t, "http") {
				link = strings.Fields(t)[0]
			}
		}
		if link == "" && (rep == nil || rep.Doc == nil) {
			a.reply(m, usage)
			return
		}
	}

	st, _ := a.T.Send(m.ChatID, "<i>Generating MediaInfo…</i>", nil, SendOpts{ReplyTo: m.ID})
	fail := func(msg string) {
		log.Printf("mediainfo failed: %s", msg)
		if st != 0 && a.T.Edit(m.ChatID, st, "<b>Error:</b> "+escape(msg), nil) == nil {
			return
		}
		a.reply(m, "<b>Error:</b> "+escape(msg))
	}

	var (
		head []byte
		name string
		err  error
	)
	if link != "" {
		head, name, err = fetchHead(link)
	} else {
		name = rep.Doc.Name
		head, err = a.T.DownloadHead(rep.Raw, miHead)
	}
	if err != nil && len(head) == 0 {
		fail(err.Error())
		return
	}
	if name == "" {
		name = "media_file"
	}
	out, err := runMediaInfo(head, name)
	if strings.TrimSpace(out) == "" {
		if err != nil {
			fail(err.Error())
		} else {
			fail("mediainfo returned no output for this file")
		}
		return
	}

	pagePath, err := tphCreate("📌 "+name, miNodes(name, out))
	if err != nil {
		log.Printf("telegraph failed: %v", err)
		// fall back to plain text so the user still gets the result
		if len([]rune(out)) < 3500 && st != 0 && a.T.Edit(m.ChatID, st, "<pre>"+escape(out)+"</pre>", nil) == nil {
			return
		}
		if st != 0 {
			_ = a.T.Delete(m.ChatID, st)
		}
		if e := a.T.SendBytes(m.ChatID, "mediainfo.txt", []byte(out), ""); e != nil {
			fail(e.Error())
		}
		return
	}
	pageURL := "https://graph.org/" + pagePath
	txt := "<b>MediaInfo:</b>\n\n➲ <b>Link:</b> " + pageURL + "\n\n<i>⏳ This link and the original file will be auto-deleted in 5 minutes.</i>"
	if st != 0 {
		if a.T.Edit(m.ChatID, st, txt, nil) != nil {
			st, _ = a.T.Send(m.ChatID, txt, nil, SendOpts{ReplyTo: m.ID})
		}
	} else {
		st, _ = a.T.Send(m.ChatID, txt, nil, SendOpts{ReplyTo: m.ID})
	}

	orig := m.ReplyToID
	if orig == 0 {
		orig = m.ID
	}
	time.AfterFunc(miExpire, func() {
		_ = tphEdit(pagePath, "Link Expired", []any{
			map[string]any{"tag": "h3", "children": []any{"🚫 This MediaInfo page has been permanently removed for copyright protection."}},
		})
		if st != 0 {
			_ = a.T.Delete(m.ChatID, st)
		}
		_ = a.T.Delete(m.ChatID, orig)
	})
}

// fetchHead downloads the first chunk of a direct link (like the Python bot).
func fetchHead(link string) ([]byte, string, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", fmt.Errorf("invalid link")
	}
	req, _ := http.NewRequest("GET", link, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 12; 2201116PI) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/107.0.0.0 Mobile Safari/537.36")
	req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", miHead-1))
	resp, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("link returned http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, miHead))
	name := path.Base(u.Path)
	if name == "" || name == "/" || name == "." {
		name = "file"
	}
	return b, name, err
}

// runMediaInfo writes the first bytes to a temp file (mediainfo needs a seekable file) and runs it.
func runMediaInfo(head []byte, name string) (string, error) {
	f, err := os.CreateTemp("", "mi-*"+filepath.Ext(name))
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(head); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "mediainfo", f.Name()).CombinedOutput()
	out := strings.ReplaceAll(string(b), f.Name(), name)
	return out, err
}

// miNodes turns raw mediainfo text into Telegraph nodes: one heading + <pre> block per section.
func miNodes(name, raw string) []any {
	nodes := []any{
		map[string]any{"tag": "h4", "children": []any{"📌 " + name}},
		map[string]any{"tag": "br"},
	}
	var buf strings.Builder
	open := false
	flush := func() {
		if open {
			nodes = append(nodes, map[string]any{"tag": "pre", "children": []any{strings.TrimRight(buf.String(), "\n")}}, map[string]any{"tag": "br"})
		}
		buf.Reset()
		open = false
	}
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
		hdr := false
		for _, s := range miSections {
			if strings.HasPrefix(line, s.name) {
				flush()
				title := strings.Replace(line, "Text", "Subtitle", 1)
				nodes = append(nodes, map[string]any{"tag": "h4", "children": []any{s.emoji + " " + title}})
				open, hdr = true, true
				break
			}
		}
		if !hdr {
			buf.WriteString(line + "\n")
			open = true
		}
	}
	flush()
	return nodes
}

// ── Telegraph API ──────────────────────────────────────────────────────────────
var (
	tphMu    sync.Mutex
	tphToken string
	tphHTTP  = &http.Client{Timeout: 20 * time.Second}
)

func tphCall(method string, form url.Values) (json.RawMessage, error) {
	resp, err := tphHTTP.PostForm("https://api.telegra.ph/"+method, form)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	if !r.OK {
		return nil, fmt.Errorf("telegraph: %s", r.Error)
	}
	return r.Result, nil
}

func tphAccount() (string, error) {
	tphMu.Lock()
	defer tphMu.Unlock()
	if tphToken != "" {
		return tphToken, nil
	}
	res, err := tphCall("createAccount", url.Values{
		"short_name": {"MediaInfo"}, "author_name": {miAuthor}, "author_url": {miAuthorURL},
	})
	if err != nil {
		return "", err
	}
	var acc struct {
		Token string `json:"access_token"`
	}
	if err := json.Unmarshal(res, &acc); err != nil || acc.Token == "" {
		return "", fmt.Errorf("telegraph: no access token")
	}
	tphToken = acc.Token
	return tphToken, nil
}

func tphCreate(title string, nodes []any) (string, error) {
	tok, err := tphAccount()
	if err != nil {
		return "", err
	}
	content, _ := json.Marshal(nodes)
	res, err := tphCall("createPage", url.Values{
		"access_token": {tok}, "title": {"MediaInfo"}, "content": {string(content)},
		"author_name": {miAuthor}, "author_url": {miAuthorURL},
	})
	if err != nil {
		return "", err
	}
	var p struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(res, &p); err != nil || p.Path == "" {
		return "", fmt.Errorf("telegraph: no page path")
	}
	return p.Path, nil
}

func tphEdit(pagePath, title string, nodes []any) error {
	tok, err := tphAccount()
	if err != nil {
		return err
	}
	content, _ := json.Marshal(nodes)
	_, err = tphCall("editPage/"+pagePath, url.Values{
		"access_token": {tok}, "title": {title}, "content": {string(content)},
		"author_name": {miAuthor}, "author_url": {miAuthorURL},
	})
	return err
}
