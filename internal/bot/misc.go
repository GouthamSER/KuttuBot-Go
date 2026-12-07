package bot

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/tg"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/poster"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
	"github.com/GouthamSER/KuttuBot-Go/internal/tgutil"
)

// ── /id /info ──────────────────────────────────────────────────────────────────
func (a *App) cmdID(m *Msg, _ string) {
	if m.Kind == KindPrivate {
		a.reply(m, fmt.Sprintf("<b>➲ First Name:</b> %s\n<b>➲ Username:</b> %s\n<b>➲ Telegram ID:</b> <code>%d</code>", escape(m.UserName), escape(m.Username), m.UserID))
		return
	}
	out := fmt.Sprintf("<b>➲ Chat ID</b>: <code>%d</code>\n", m.ChatID)
	if m.UserID != 0 {
		out += fmt.Sprintf("<b>➲ User ID</b>: <code>%d</code>\n", m.UserID)
	} else {
		out += "<b>➲ User ID</b>: <code>Anonymous</code>\n"
	}
	src := m.Doc
	if rep := a.T.Replied(m.ChatID, m.ReplyToID); rep != nil && rep.Doc != nil {
		src = rep.Doc
	}
	if src != nil {
		out += fmt.Sprintf("<b>%s</b>: <code>%s</code>\n", src.Kind, tgutil.EncodeFileID(src.Ref))
	}
	a.reply(m, out)
}

func (a *App) cmdInfo(m *Msg, args string) {
	id, name := m.UserID, m.UserName
	if args != "" {
		uid, n, err := a.T.ResolveUser(args)
		if err != nil {
			a.reply(m, "Cannot find that user. Make sure I have met him before.")
			return
		}
		id = uid
		if n != "" {
			name = n
		}
	}
	banned := ""
	if st := db.GetBanStatus(a.ctx(), id); st.IsBanned {
		banned = "\n<b>Banned:</b> yes (" + escape(st.BanReason) + ")"
	}
	_, _ = a.T.Send(m.ChatID, fmt.Sprintf("<b>⚡️ User Information ⚡️</b>\n\n<b>🆔 User ID:</b> <code>%d</code>\n<b>👤 Name:</b> %s%s", id, mention(id, name), banned),
		Keyboard{Row(CB("🔐 Close", "close_data"))}, SendOpts{ReplyTo: m.ID})
}

// ── /imdb ──────────────────────────────────────────────────────────────────────
func (a *App) cmdIMDb(m *Msg, args string) {
	if args == "" {
		a.reply(m, "Give me a movie / series Name")
		return
	}
	k, _ := a.T.Send(m.ChatID, "🔍 Searching...", nil, SendOpts{ReplyTo: m.ID})
	ctx, cancel := context.WithTimeout(a.ctx(), 15*time.Second)
	defer cancel()
	res, _ := poster.Suggest(ctx, args)
	if len(res) == 0 {
		_ = a.T.Edit(m.ChatID, k, "❌ No results found on IMDb.", nil)
		return
	}
	var kb Keyboard
	for _, r := range res {
		kb = append(kb, Row(CB(lbl(fmt.Sprintf("%s - %s", r.Title, orNA(r.Year)), 60), "imdb#"+r.IMDbID)))
	}
	_ = a.T.Edit(m.ChatID, k, "🎬 Here is what I found:", kb)
}

func (a *App) cbIMDb(c *Cb) {
	_, id, _ := strings.Cut(c.Data, "#")
	ctx, cancel := context.WithTimeout(a.ctx(), 40*time.Second)
	defer cancel()
	d, err := poster.Details(ctx, id)
	if err != nil || d == nil {
		tid := strings.TrimPrefix(strings.TrimPrefix(id, "imdbio_"), "omdb_")
		if regexp.MustCompile(`^tt\d+$`).MatchString(tid) {
			_ = a.T.Edit(c.ChatID, c.MsgID, "⚠️ IMDb is slow right now, so full details could not load.\nTry again in a moment, or open it on IMDb:",
				Keyboard{Row(URL("🔗 Open on IMDb", "https://www.imdb.com/title/"+tid+"/")), Row(CB("🔁 Try again", c.Data))})
			a.T.Answer(c.QueryID, "⚠️ IMDb is slow right now. Try again.", false, "")
		} else {
			a.T.Answer(c.QueryID, "❌ Could not fetch details.", true, "")
		}
		return
	}
	caption := a.renderTemplate(a.C.IMDBTemplate, d.Title, d)
	kb := Keyboard{Row(URL("🔗 "+d.Title+" on IMDb", d.URL))}
	if d.Poster != "" {
		if _, err := a.T.SendPhoto(c.ChatID, d.Poster, caption, kb, SendOpts{}); err == nil {
			_ = a.T.Delete(c.ChatID, c.MsgID)
			a.T.Answer(c.QueryID, "", false, "")
			return
		}
		if d.Thumb != "" {
			if _, err := a.T.SendPhoto(c.ChatID, d.Thumb, caption, kb, SendOpts{}); err == nil {
				_ = a.T.Delete(c.ChatID, c.MsgID)
				a.T.Answer(c.QueryID, "", false, "")
				return
			}
		}
	}
	_ = a.T.Edit(c.ChatID, c.MsgID, caption, kb)
	a.T.Answer(c.QueryID, "", false, "")
}

// ── /usage /link ───────────────────────────────────────────────────────────────
func (a *App) cmdUsage(m *Msg) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	up := time.Since(a.started).Round(time.Second)
	a.reply(m, fmt.Sprintf("<b>📊 Live Usage</b>\n\n<b>⏱ Uptime:</b> <code>%s</code>\n<b>🧠 Memory:</b> <code>%s</code>\n<b>🧵 Goroutines:</b> <code>%d</code>\n<b>⚙️ CPUs:</b> <code>%d</code>",
		up, names.Size(int64(ms.Alloc)), runtime.NumGoroutine(), runtime.NumCPU()))
}

func (a *App) cmdLink(m *Msg, args string) {
	if args == "" {
		a.reply(m, "<b>❗ No Movie Name Provided!</b>\n\n<blockquote>📌 <b>Usage:</b>  <code>/link &lt;movie name&gt;</code>\n\n📎 <b>Example:</b>\n   <code>/link game of thrones</code></blockquote>")
		return
	}
	slug := strings.ReplaceAll(strings.ToLower(args), " ", "-")
	link := "https://t.me/" + state.UName + "?start=getfile-" + slug
	share := "https://telegram.me/share/url?url=" + link
	_, _ = a.T.Send(m.ChatID, fmt.Sprintf("<b>🔗 Deep Link Generated!</b>\n\n━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n🎬 <b>Movie  :</b>  <code>%s</code>\n🤖 <b>Bot    :</b>  @%s\n━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n\n📎 <b>Your Link:</b>\n<code>%s</code>",
		escape(args), state.UName, link), Keyboard{Row(URL("📤 Share This Link", share))}, SendOpts{ReplyTo: m.ID, NoPreview: true})
}

// ── /movies /series ────────────────────────────────────────────────────────────
var (
	seriesRe  = regexp.MustCompile(`(?i)(s\d{1,2}[\s\.\-_]*e\d{1,2}|season[\s\.\-_]*\d+|episode[\s\.\-_]*\d+|\b\d+x\d+\b)`)
	episodeRe = regexp.MustCompile(`(?i)s(\d{1,2})[\s\.\-_]*e(\d{1,2})`)
	vidExt    = regexp.MustCompile(`(?i)\.(mkv|mp4|avi|mov|wmv|flv|webm)$`)
	sepRe     = regexp.MustCompile(`[\._\-]+`)
	listMu    sync.Mutex
	listAt    = map[string]time.Time{}
	listMov   []string
	listSer   map[string][]int
	serOrder  []string
)

func (a *App) cmdMovies(m *Msg) {
	listMu.Lock()
	if time.Since(listAt["m"]) > 5*time.Minute {
		files, _ := db.Recent(a.ctx(), 150)
		seen := map[string]bool{}
		listMov = nil
		for _, f := range files {
			if seriesRe.MatchString(f.FileName) {
				continue
			}
			n := strings.TrimSpace(vidExt.ReplaceAllString(f.FileName, ""))
			if n != "" && !seen[n] {
				seen[n] = true
				listMov = append(listMov, n)
			}
			if len(listMov) >= 30 {
				break
			}
		}
		listAt["m"] = time.Now()
	}
	movies := append([]string{}, listMov...)
	listMu.Unlock()
	if len(movies) == 0 {
		id, _ := a.T.Send(m.ChatID, "❌ No recent movies found.", nil, SendOpts{ReplyTo: m.ID})
		a.deleteLater(5*time.Second, m.ChatID, id)
		return
	}
	txt := "<b>🎬 Latest Movies:</b>\n\n"
	for _, n := range movies {
		txt += "✅ <code>" + escape(n) + "</code>\n"
	}
	id, _ := a.T.Send(m.ChatID, cut(txt, 4000), nil, SendOpts{ReplyTo: m.ID})
	a.deleteLater(120*time.Second, m.ChatID, id, m.ID)
}

func (a *App) cmdSeries(m *Msg) {
	listMu.Lock()
	if time.Since(listAt["s"]) > 5*time.Minute {
		files, _ := db.Recent(a.ctx(), 500)
		listSer, serOrder = map[string][]int{}, nil
		for _, f := range files {
			mm := episodeRe.FindStringSubmatchIndex(f.FileName)
			if mm == nil {
				continue
			}
			ep, _ := strconv.Atoi(f.FileName[mm[4]:mm[5]])
			title := strings.Join(strings.Fields(sepRe.ReplaceAllString(strings.TrimSpace(f.FileName[:mm[0]]), " ")), " ")
			if title == "" {
				continue
			}
			if _, ok := listSer[title]; !ok {
				serOrder = append(serOrder, title)
			}
			if !containsInt(listSer[title], ep) {
				listSer[title] = append(listSer[title], ep)
			}
			if len(serOrder) >= 50 {
				break
			}
		}
		listAt["s"] = time.Now()
	}
	txt := "<b>📺 Latest Series:</b>\n\n"
	for _, t := range serOrder {
		eps := append([]int{}, listSer[t]...)
		sortInts(eps)
		var s []string
		for _, e := range eps {
			s = append(s, strconv.Itoa(e))
		}
		txt += "✅ <b>" + escape(t) + "</b> - Episodes " + strings.Join(s, ", ") + "\n"
	}
	empty := len(serOrder) == 0
	listMu.Unlock()
	if empty {
		id, _ := a.T.Send(m.ChatID, "❌ No recent series episodes found.", nil, SendOpts{ReplyTo: m.ID})
		a.deleteLater(5*time.Second, m.ChatID, id)
		return
	}
	id, _ := a.T.Send(m.ChatID, cut(txt, 4000), nil, SendOpts{ReplyTo: m.ID})
	a.deleteLater(120*time.Second, m.ChatID, id, m.ID)
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
func containsInt(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}
func sortInts(l []int) {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j] < l[j-1]; j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

// ── /mediainfo ─────────────────────────────────────────────────────────────────
func (a *App) cmdMediaInfo(m *Msg) {
	if _, err := exec.LookPath("mediainfo"); err != nil {
		a.reply(m, "mediainfo is not installed on this server.")
		return
	}
	rep := a.T.Replied(m.ChatID, m.ReplyToID)
	if rep == nil || rep.Doc == nil {
		a.reply(m, "<b>Usage:</b>\n• Reply to a media file: <code>/mi</code>")
		return
	}
	st, _ := a.T.Send(m.ChatID, "⏳ Reading media…", nil, SendOpts{ReplyTo: m.ID})
	fail := func(msg string) {
		log.Printf("mediainfo failed: %s", msg)
		if st != 0 {
			if err := a.T.Edit(m.ChatID, st, "<b>Error:</b> "+escape(msg), nil); err == nil {
				return
			}
		}
		a.reply(m, "<b>Error:</b> "+escape(msg))
	}
	head, err := a.T.DownloadHead(rep.Raw, 8<<20)
	if err != nil && len(head) == 0 {
		fail(err.Error())
		return
	}
	out, err := runMediaInfo(head, rep.Doc.Name)
	if err != nil && strings.TrimSpace(out) == "" {
		fail(err.Error())
		return
	}
	out = strings.TrimSpace(out)
	if out == "" {
		fail("mediainfo returned nothing for this file")
		return
	}
	if len([]rune(out)) < 3500 {
		if st != 0 && a.T.Edit(m.ChatID, st, "<pre>"+escape(out)+"</pre>", nil) == nil {
			return
		}
		a.reply(m, "<pre>"+escape(out)+"</pre>")
		return
	}
	if st != 0 {
		_ = a.T.Delete(m.ChatID, st)
	}
	if err := a.T.SendBytes(m.ChatID, "mediainfo.txt", []byte(out), ""); err != nil {
		fail(err.Error())
	}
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
	out := string(b)
	if name != "" {
		out = strings.ReplaceAll(out, f.Name(), name)
	}
	return out, err
}

// ── connections ────────────────────────────────────────────────────────────────
func (a *App) cmdConnect(m *Msg, args string) {
	if m.UserID == 0 {
		a.reply(m, fmt.Sprintf("You are anonymous admin. Use /connect %d in PM", m.ChatID))
		return
	}
	var grp int64
	if m.Kind == KindPrivate {
		if _, err := fmt.Sscan(args, &grp); err != nil {
			a.reply(m, "<b>Enter in correct format!</b>\n\n<code>/connect groupid</code>\n\n<i>Get your Group id by adding this bot to your group and use  <code>/id</code></i>")
			return
		}
	} else {
		grp = m.ChatID
	}
	if !a.T.IsAdmin(grp, m.UserID) && !a.isAdmin(m.UserID) {
		a.reply(m, "You should be an admin in Given group!")
		return
	}
	if !a.T.IsAdmin(grp, state.ME) {
		a.reply(m, "Add me as an admin in group")
		return
	}
	title := a.T.ChatTitle(grp)
	if db.AddConnection(a.ctx(), grp, m.UserID) {
		a.reply(m, "Successfully connected to <b>"+escape(title)+"</b>\nNow manage your group from my pm !")
		if m.Kind != KindPrivate {
			_, _ = a.T.Send(m.UserID, "Connected to <b>"+escape(title)+"</b> !", nil, SendOpts{})
		}
	} else {
		a.reply(m, "You're already connected to this chat!")
	}
}

func (a *App) cmdDisconnect(m *Msg) {
	if m.UserID == 0 {
		return
	}
	if m.Kind == KindPrivate {
		a.reply(m, "Run /connections to view or disconnect from groups!")
		return
	}
	if !a.T.IsAdmin(m.ChatID, m.UserID) && !a.isAdmin(m.UserID) {
		return
	}
	if db.DeleteConnection(a.ctx(), m.UserID, m.ChatID) {
		a.reply(m, "Successfully disconnected from this chat")
	} else {
		a.reply(m, "This chat isn't connected to me!\nDo /connect to connect.")
	}
}

func (a *App) cmdConnections(m *Msg) {
	ctx := a.ctx()
	ids := db.AllConnections(ctx, m.UserID)
	var kb Keyboard
	for _, g := range ids {
		t := a.T.ChatTitle(g)
		if t == "" {
			continue
		}
		act := ""
		if db.IfActive(ctx, m.UserID, g) {
			act = " - ACTIVE"
		}
		kb = append(kb, Row(CB(t+act, fmt.Sprintf("groupcb:%d:%s", g, act))))
	}
	if len(kb) == 0 {
		a.reply(m, "There are no active connections!! Connect to some groups first.")
		return
	}
	_, _ = a.T.Send(m.ChatID, "Your connected group details ;\n\n", kb, SendOpts{ReplyTo: m.ID})
}

// ── inline mode ────────────────────────────────────────────────────────────────
func (a *App) OnInline(q *InlineQ) {
	defer func() {
		if r := recover(); r != nil {
			a.logf("panic in inline handler: %v", r)
		}
	}()
	ctx := a.ctx()
	cache := a.C.CacheTime
	if len(a.C.AuthUsers) > 0 || a.C.AuthChannel != "" {
		cache = 0
	}
	if len(a.C.AuthUsers) > 0 {
		if !inInts(a.C.AuthUsers, q.UserID) {
			_ = a.T.AnswerInline(q, nil, "", 0, "okDa", "hehe")
			return
		}
	} else if state.IsBannedUser(q.UserID) {
		_ = a.T.AnswerInline(q, nil, "", 0, "okDa", "hehe")
		return
	}
	if a.C.AuthChannel != "" && !a.T.IsSubscribed(a.C.AuthChannel, q.UserID) {
		_ = a.T.AnswerInline(q, nil, "", 0, "You have to subscribe my channel to use the bot", "subscribe")
		return
	}
	str, fileType := strings.TrimSpace(q.Query), ""
	if i := strings.Index(q.Query, "|"); i >= 0 {
		str, fileType = strings.TrimSpace(q.Query[:i]), strings.ToLower(strings.TrimSpace(q.Query[i+1:]))
	}
	offset, _ := strconv.Atoi(q.Offset)
	files, next, _, _ := db.Search(ctx, str, fileType, 10, offset)
	if len(files) == 0 {
		t := "❌ No results"
		if str != "" {
			t += " for \"" + str + "\""
		}
		_ = a.T.AnswerInline(q, nil, "", cache, t, "okay")
		return
	}
	var results []tg.InputBotInlineResultClass
	for _, f := range files {
		doc, err := inputDoc(f.FileID)
		if err != nil {
			continue
		}
		text, ents := tgutil.ParseHTML(a.caption(&f))
		results = append(results, &tg.InputBotInlineResultDocument{
			ID: f.FileID, Type: "file", Title: f.FileName,
			Description: fmt.Sprintf("Size: %s\nType: %s", names.Size(f.FileSize), f.FileType),
			Document:    doc,
			SendMessage: &tg.InputBotInlineMessageMediaAuto{Message: text, Entities: entities(ents),
				ReplyMarkup: markup(Keyboard{{Btn{Text: "Search again", SwitchInline: str}}})},
		})
	}
	nxt := ""
	if next >= 0 {
		nxt = strconv.Itoa(next)
	}
	sw := "📁 Results "
	if str != "" {
		sw += " for " + str
	}
	if err := a.T.AnswerInline(q, results, nxt, cache, sw, "start"); err != nil {
		a.logf("inline answer: %v", err)
	}
}

var _ = script.StartTxt
