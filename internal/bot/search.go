package bot

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/tgerr"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/poster"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
)

const btnTextMax = 100

var (
	languages = [][2]string{{"Multi", "multi"}, {"Maʟᴀʏaʟᴀᴍ", "mal"}, {"Taᴍɪʟ", "tam"}, {"Kaɴɴaᴅᴀ", "kan"},
		{"Enɢʟɪꜱʜ", "eng"}, {"Teʟᴜɢᴜ", "tel"}, {"Hiɴᴅɪ", "hin"}}
	qualities = []string{"2160p", "1440p", "1080p", "720p", "540p", "480p", "360p", "Other"}
	extTail   = regexp.MustCompile(`\.[A-Za-z0-9]{2,4}$`)
)

// lbl shortens a button label, keeping the file extension visible.
func lbl(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	r := []rune(text)
	if len(r) <= limit {
		return text
	}
	tail := extTail.FindString(text)
	cut := limit - len([]rune(tail)) - 1
	if cut < 1 {
		cut = 1
	}
	if cut > len(r) {
		cut = len(r)
	}
	return strings.TrimRight(string(r[:cut]), " ") + "…" + tail
}

func shrink(kb Keyboard, limit int) Keyboard {
	for i := range kb {
		for j := range kb[i] {
			if len([]rune(kb[i][j].Text)) > limit {
				kb[i][j].Text = lbl(kb[i][j].Text, limit)
			}
		}
	}
	return kb
}

func pages(total int64) int { return int(math.Ceil(float64(total) / 10)) }

func filterRows(key string) Keyboard {
	return Keyboard{Row(CB("Lᴀɴɢᴜᴀɢᴇs 💭", "languages#"+key), CB("Qᴜᴀʟɪᴛʏ 💯", "qualities#"+key))}
}

func selectRow(key string, offset int, req int64, n int) Keyboard {
	if n <= 1 {
		return nil
	}
	return Keyboard{Row(CB("☑️ Select Files", fmt.Sprintf("selst#%s#%d#%d", key, offset, req)))}
}

func fileRows(files []db.Media, s db.Settings, pre string) Keyboard {
	var kb Keyboard
	for _, f := range files {
		text := fmt.Sprintf("%s [%s]", f.FileName, names.Size(f.FileSize))
		if s.Button {
			text = fmt.Sprintf("📁[%s]-🎭-%s", names.Size(f.FileSize), f.FileName)
		}
		kb = append(kb, Row(CB(lbl(text, btnTextMax), pre+"#"+f.FileID)))
	}
	return kb
}

func prepend(top Keyboard, kb Keyboard) Keyboard { return append(append(Keyboard{}, top...), kb...) }

func (a *App) filePre(s db.Settings) string {
	if s.FileSecure {
		return "filep"
	}
	return "file"
}

// ── message entry point ────────────────────────────────────────────────────────
// giveFilter handles plain text: manual filters first, then auto filter.
func (a *App) giveFilter(m *Msg) {
	if !a.manualFilters(m, "") {
		a.autoFilter(m, nil)
	}
}

type spollData struct {
	Search string
	Files  []db.Media
	Next   int
	Total  int64
	Origin *Msg // the user's message
}

var skipPrefix = regexp.MustCompile(`^(/|,|!|\.|[\x{1F600}-\x{1F64F}])`)

func (a *App) autoFilter(m *Msg, sp *spollData) {
	ctx := a.ctx()
	var (
		search string
		files  []db.Media
		next   int
		total  int64
		s      db.Settings
	)
	msg := m
	if sp == nil {
		if strings.HasPrefix(m.Text, "/") || skipPrefix.MatchString(m.Text) {
			return
		}
		if n := len([]rune(m.Text)); !(1 < n && n < 100) {
			return
		}
		search = strings.ToLower(strings.TrimSpace(m.Text))
		s = state.GetSettings(ctx, m.ChatID)
		var err error
		files, next, total, err = db.Search(ctx, search, "", 10, 0)
		if err != nil {
			a.logf("search failed: %v", err)
			return
		}
		if len(files) == 0 {
			if s.SpellCheck {
				a.spellCheck(m)
			}
			return
		}
	} else {
		msg = sp.Origin
		s = state.GetSettings(ctx, msg.ChatID)
		search, files, next, total = sp.Search, sp.Files, sp.Next, sp.Total
	}

	pre := a.filePre(s)
	key := fmt.Sprintf("%d-%d", msg.ChatID, msg.ID)
	req := msg.UserID
	a.mu.Lock()
	a.fresh[key], a.buttons[key], a.reqUser[key] = search, search, req
	trimMap(a.fresh, 250)
	trimMap(a.buttons, 250)
	trimMap(a.reqUser, 500)
	a.mu.Unlock()

	kb := a.firstPage(files, s, pre, key, req, next, total)

	var (
		info  *poster.Full
		cap   = script.Fmt(script.ResultTxt, escape(search))
		photo string
	)
	if s.IMDB {
		info = a.imdbFor(search, files[0].FileName)
	}
	if info != nil {
		cap = a.renderTemplate(s.Template, search, info)
		photo = info.Poster
	}

	id, err := a.sendResult(msg, photo, info, cap, kb)
	if err != nil {
		a.logf("send result failed: %v", err)
		return
	}
	go a.autoDeleteResult(msg.ChatID, id, 5*time.Minute)
}

func (a *App) firstPage(files []db.Media, s db.Settings, pre, key string, req int64, next int, total int64) Keyboard {
	kb := fileRows(files, s, pre)
	kb = prepend(append(filterRows(key), selectRow(key, 0, req, len(files))...), kb)
	if next >= 0 {
		kb = append(kb, Row(CB(fmt.Sprintf("📃 1/%d", pages(total)), "pages"), CB("NEXT ▶️", fmt.Sprintf("next_%d_%s_%d", req, key, next))))
	} else {
		kb = append(kb, Row(CB("📃 1/1", "pages")))
	}
	return kb
}

func (a *App) sendResult(msg *Msg, photo string, info *poster.Full, cap string, kb Keyboard) (int, error) {
	send := func(k Keyboard) (int, error) {
		if photo != "" {
			id, err := a.T.SendPhoto(msg.ChatID, photo, cap, k, SendOpts{ReplyTo: msg.ID})
			if err == nil {
				return id, nil
			}
			if tgerr.Is(err, "REPLY_MARKUP_TOO_LONG") {
				return 0, err
			}
			if info != nil && info.Thumb != "" && info.Thumb != photo {
				if id, err2 := a.T.SendPhoto(msg.ChatID, info.Thumb, cap, k, SendOpts{ReplyTo: msg.ID}); err2 == nil {
					return id, nil
				}
			}
			a.logf("poster send failed, falling back to text: %v", err)
		}
		return a.T.Send(msg.ChatID, cap, k, SendOpts{ReplyTo: msg.ID})
	}
	id, err := send(kb)
	if tgerr.Is(err, "REPLY_MARKUP_TOO_LONG") {
		a.logf("reply markup too long, retrying with short labels")
		return send(shrink(kb, 40))
	}
	return id, err
}

// imdbFor finds poster/details for a search (title + year taken from the search text or the first file name).
func (a *App) imdbFor(search, fileName string) *poster.Full {
	title, year := search, ""
	if m := regexp.MustCompile(`[1-2]\d{3}$`).FindString(search); m != "" {
		year = m
		title = strings.TrimSpace(strings.TrimSuffix(search, m))
	} else if m := regexp.MustCompile(`[1-2]\d{3}`).FindString(fileName); m != "" {
		year = m
	}
	p := names.Parse(fileName)
	kind := p.Kind
	ctx, cancel := context.WithTimeout(a.ctx(), 12*time.Second)
	defer cancel()
	base := poster.Get(title, year, kind, false)
	if base.IMDbID == "" {
		return nil
	}
	if f, err := poster.Details(ctx, base.IMDbID); err == nil && f != nil {
		if f.Poster == "" {
			f.Poster, f.Thumb = base.Poster, base.Thumb
		}
		return f
	}
	return &poster.Full{Info: base, URL: "https://www.imdb.com/title/" + base.IMDbID + "/", Kind: kind}
}

func orNA(s string) string {
	if strings.TrimSpace(s) == "" {
		return "N/A"
	}
	return s
}

func (a *App) renderTemplate(tpl, query string, f *poster.Full) string {
	rating := "N/A"
	if f.Rating > 0 {
		rating = strconv.FormatFloat(f.Rating, 'f', 1, 64)
	}
	plot := f.Plot
	if !a.C.LongIMDBDescription && len([]rune(plot)) > 500 {
		plot = string([]rune(plot)[:500]) + "..."
	}
	return script.Named(fixTemplate(tpl), map[string]string{
		"query": query, "title": escape(f.Title), "year": orNA(f.Year), "rating": rating,
		"genres": orNA(strings.Join(f.Genres, ", ")), "plot": escape(plot), "url": f.URL, "imdb_id": f.IMDbID,
		"kind": f.Kind, "runtime": orNA(f.Runtime), "director": orNA(f.Director), "cast": orNA(f.Cast),
		"release_date": orNA(f.Released), "poster": f.Poster, "certificates": orNA(f.Rating18),
		"votes": "N/A", "aka": "N/A", "seasons": "N/A", "box_office": "N/A", "localized_title": escape(f.Title),
		"countries": "N/A", "languages": "N/A", "writer": "N/A", "producer": "N/A", "composer": "N/A",
		"cinematographer": "N/A", "music_team": "N/A", "distributors": "N/A",
	})
}

// ── next page ──────────────────────────────────────────────────────────────────
func (a *App) cbNext(c *Cb) {
	p := strings.SplitN(c.Data, "_", 4)
	if len(p) != 4 {
		return
	}
	req, _ := strconv.ParseInt(p[1], 10, 64)
	key := p[2]
	offset, _ := strconv.Atoi(p[3])
	if req != 0 && req != c.UserID {
		a.T.Answer(c.QueryID, "Search for Yourself 🔎", true, "")
		return
	}
	search := a.searchOf(key)
	if search == "" {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	files, next, total, err := db.Search(a.ctx(), search, "", 10, offset)
	if err != nil || len(files) == 0 {
		a.T.Answer(c.QueryID, "", false, "")
		return
	}
	s := state.GetSettings(a.ctx(), c.ChatID)
	kb := fileRows(files, s, "files")
	kb = prepend(append(filterRows(key), selectRow(key, offset, req, len(files))...), kb)
	var back = -1 // -1 = no back button
	switch {
	case offset == 0:
	case offset <= 10:
		back = 0
	default:
		back = offset - 10
	}
	pg := fmt.Sprintf("📃 %d / %d", int(math.Ceil(float64(offset)/10))+1, pages(total))
	backBtn := CB("◀️ BACK", fmt.Sprintf("next_%d_%s_%d", req, key, max(back, 0)))
	nextBtn := CB("NEXT ▶️", fmt.Sprintf("next_%d_%s_%d", req, key, next))
	switch {
	case next < 0:
		kb = append(kb, Row(backBtn, CB(pg, "pages")))
	case back < 0:
		kb = append(kb, Row(CB(pg, "pages"), nextBtn))
	default:
		kb = append(kb, Row(backBtn, CB(pg, "pages"), nextBtn))
	}
	a.editMarkup(c, kb)
	a.T.Answer(c.QueryID, "", false, "")
}

func (a *App) searchOf(key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := a.buttons[key]; s != "" {
		return s
	}
	return a.fresh[key]
}

func (a *App) editMarkup(c *Cb, kb Keyboard) {
	if err := a.T.EditMarkup(c.ChatID, c.MsgID, kb); err != nil && err != ErrNotModified {
		a.logf("edit markup: %v", err)
	}
}

// ── language / quality filters ────────────────────────────────────────────────
func (a *App) notYours(c *Cb, key string) bool {
	a.mu.Lock()
	req, ok := a.reqUser[key]
	a.mu.Unlock()
	if ok && req != 0 && req != c.UserID {
		a.T.Answer(c.QueryID, "⚠️ This is not your request!", true, "")
		return true
	}
	return false
}

func (a *App) cbLanguages(c *Cb) {
	_, key, _ := strings.Cut(c.Data, "#")
	if a.notYours(c, key) {
		return
	}
	kb := Keyboard{Row(CB("🌐 Sᴇʟᴇᴄᴛ Lᴀɴɢᴜᴀɢᴇ", "pages"))}
	for i := 0; i < len(languages); i += 3 {
		var row []Btn
		for _, l := range languages[i:min(i+3, len(languages))] {
			row = append(row, CB(l[0], "fl#"+l[1]+"#"+key))
		}
		kb = append(kb, row)
	}
	kb = append(kb, Row(CB("↭ ʙᴀᴄᴋ ᴛᴏ ʜᴏᴍᴇ ↭", "fl#homepage#"+key)))
	a.editMarkup(c, kb)
	a.T.Answer(c.QueryID, "", false, "")
}

func (a *App) cbQualities(c *Cb) {
	_, key, _ := strings.Cut(c.Data, "#")
	if a.notYours(c, key) {
		return
	}
	kb := Keyboard{Row(CB("🎥 Sᴇʟᴇᴄᴛ Qᴜᴀʟɪᴛʏ", "pages"))}
	for i := 0; i+1 < len(qualities); i += 2 {
		kb = append(kb, Row(CB(qualities[i], "fq#"+strings.ToLower(qualities[i])+"#"+key),
			CB(qualities[i+1], "fq#"+strings.ToLower(qualities[i+1])+"#"+key)))
	}
	kb = append(kb, Row(CB("↭ ʙᴀᴄᴋ ᴛᴏ ʜᴏᴍᴇ ↭", "fq#homepage#"+key)))
	a.editMarkup(c, kb)
	a.T.Answer(c.QueryID, "", false, "")
}

// cbFilterApply handles fl#<lang>#<key> and fq#<quality>#<key>.
func (a *App) cbFilterApply(c *Cb, quality bool) {
	p := strings.SplitN(c.Data, "#", 3)
	if len(p) != 3 {
		return
	}
	val, key := p[1], p[2]
	if a.notYours(c, key) {
		return
	}
	a.mu.Lock()
	base := a.fresh[key]
	a.mu.Unlock()
	if base == "" {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	search := base
	if val != "homepage" {
		search = base + " " + val
	}
	a.mu.Lock()
	a.buttons[key] = search
	a.mu.Unlock()
	files, next, total, err := db.Search(a.ctx(), search, "", 10, 0)
	if err != nil || len(files) == 0 {
		a.T.Answer(c.QueryID, "🚫 No Files Found 🚫", true, "")
		return
	}
	s := state.GetSettings(a.ctx(), c.ChatID)
	kb := a.firstPage(files, s, a.filePre(s), key, c.UserID, next, total)
	if quality && val != "homepage" {
		kb = append(kb, Row(CB("↭ ʙᴀᴄᴋ ᴛᴏ ʜᴏᴍᴇ ↭", "fq#homepage#"+key)))
	}
	a.editMarkup(c, kb)
	if quality {
		a.T.Answer(c.QueryID, "", false, "")
	} else {
		label := "Home"
		if val != "homepage" {
			label = strings.ToUpper(val)
		}
		a.T.Answer(c.QueryID, "✅ "+label+" results loaded!", false, "")
	}
}

// ── select mode ────────────────────────────────────────────────────────────────
func (a *App) selKey(c *Cb) string { return fmt.Sprintf("%d:%d", c.ChatID, c.MsgID) }

func (a *App) selectKeyboard(mk string) Keyboard {
	a.mu.Lock()
	defer a.mu.Unlock()
	var kb Keyboard
	for _, f := range a.selFiles[mk] {
		mark := "⬜"
		if a.selected[mk][f.FileID] {
			mark = "✅"
		}
		kb = append(kb, Row(CB(lbl(mark+" "+f.FileName, btnTextMax), "tick#"+mk+"#"+f.FileID)))
	}
	kb = append(kb, Row(CB("🔙 Back", "selback#"+mk), CB(fmt.Sprintf("✅ Send All (%d)", len(a.selected[mk])), "sendall#"+mk)))
	return kb
}

func (a *App) cbSelStart(c *Cb) {
	p := strings.Split(c.Data, "#")
	if len(p) != 4 {
		return
	}
	key := p[1]
	offset, _ := strconv.Atoi(p[2])
	req, _ := strconv.ParseInt(p[3], 10, 64)
	if req != 0 && req != c.UserID {
		a.T.Answer(c.QueryID, "Search for Yourself 🔎", true, "")
		return
	}
	search := a.searchOf(key)
	if search == "" {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	files, _, _, err := db.Search(a.ctx(), search, "", 10, offset)
	if err != nil || len(files) == 0 {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	mk := a.selKey(c)
	a.mu.Lock()
	a.selFiles[mk], a.selected[mk], a.selMeta[mk] = files, map[string]bool{}, selMeta{key, offset, req}
	trimMap(a.selFiles, 250)
	trimMap(a.selected, 250)
	trimMap(a.selMeta, 250)
	a.mu.Unlock()
	a.editMarkup(c, a.selectKeyboard(mk))
	a.T.Answer(c.QueryID, "Tap files to select, then Send All ✅", false, "")
}

func (a *App) cbTick(c *Cb) {
	p := strings.SplitN(c.Data, "#", 3)
	if len(p) != 3 {
		return
	}
	mk, fid := p[1], p[2]
	a.mu.Lock()
	meta, ok := a.selMeta[mk]
	a.mu.Unlock()
	if !ok {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	if meta.Req != 0 && meta.Req != c.UserID {
		a.T.Answer(c.QueryID, "Search for Yourself 🔎", true, "")
		return
	}
	a.mu.Lock()
	if a.selected[mk] == nil {
		a.selected[mk] = map[string]bool{}
	}
	if a.selected[mk][fid] {
		delete(a.selected[mk], fid)
	} else {
		a.selected[mk][fid] = true
	}
	a.mu.Unlock()
	a.editMarkup(c, a.selectKeyboard(mk))
	a.T.Answer(c.QueryID, "", false, "")
}

func (a *App) cbSelBack(c *Cb) {
	_, mk, _ := strings.Cut(c.Data, "#")
	a.mu.Lock()
	meta, ok := a.selMeta[mk]
	delete(a.selMeta, mk)
	delete(a.selected, mk)
	delete(a.selFiles, mk)
	a.mu.Unlock()
	if !ok {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	if meta.Req != 0 && meta.Req != c.UserID {
		a.T.Answer(c.QueryID, "Search for Yourself 🔎", true, "")
		return
	}
	search := a.searchOf(meta.Key)
	files, next, total, err := db.Search(a.ctx(), search, "", 10, meta.Offset)
	if search == "" || err != nil || len(files) == 0 {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	s := state.GetSettings(a.ctx(), c.ChatID)
	kb := fileRows(files, s, a.filePre(s))
	kb = prepend(append(filterRows(meta.Key), selectRow(meta.Key, meta.Offset, meta.Req, len(files))...), kb)
	if next >= 0 {
		kb = append(kb, Row(CB(fmt.Sprintf("📃 1/%d", pages(total)), "pages"), CB("NEXT ▶️", fmt.Sprintf("next_%d_%s_%d", meta.Req, meta.Key, next))))
	} else {
		kb = append(kb, Row(CB("📃 1/1", "pages")))
	}
	a.editMarkup(c, kb)
	a.T.Answer(c.QueryID, "", false, "")
}

func (a *App) cbSendAll(c *Cb) {
	_, mk, _ := strings.Cut(c.Data, "#")
	a.mu.Lock()
	meta, ok := a.selMeta[mk]
	var ids []string
	for id := range a.selected[mk] {
		ids = append(ids, id)
	}
	files := map[string]db.Media{}
	for _, f := range a.selFiles[mk] {
		files[f.FileID] = f
	}
	a.mu.Unlock()
	if !ok {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	if meta.Req != 0 && meta.Req != c.UserID {
		a.T.Answer(c.QueryID, "Search for Yourself 🔎", true, "")
		return
	}
	if len(ids) == 0 {
		a.T.Answer(c.QueryID, "⚠️ No files selected!", true, "")
		return
	}
	a.T.Answer(c.QueryID, fmt.Sprintf("📤 Sending %d file(s) to your PM...", len(ids)), true, "")
	s := state.GetSettings(a.ctx(), c.ChatID)
	sent := 0
	for _, id := range ids {
		f, ok := files[id]
		if !ok {
			continue
		}
		msgID, err := a.sendStored(c.UserID, &f, s.FileSecure)
		if err != nil {
			if err == ErrBlocked || strings.Contains(err.Error(), ErrBlocked.Error()) {
				break
			}
			a.logf("send all: %v", err)
			continue
		}
		sent++
		go a.autoDeleteFile(c.UserID, msgID, a.C.AutoDeleteTime)
	}
	a.mu.Lock()
	a.selected[mk] = map[string]bool{}
	a.mu.Unlock()
	_, _ = a.T.Send(c.UserID, fmt.Sprintf("✅ Sent %d/%d file(s) to your PM.", sent, len(ids)), nil, SendOpts{})
	a.editMarkup(c, a.selectKeyboard(mk))
}

// ── spell check ────────────────────────────────────────────────────────────────
var spellClean = regexp.MustCompile(`(?i)\b(pl(i|e)*?(s|z+|ease|se|ese|(e+)s(e)?)|((send|snd|giv(e)?|gib)(\sme)?)|movie(s)?|new|latest|br((o|u)h?)*|^h(e|a)?(l)*(o)*|mal(ayalam)?|t(h)?amil|file|that|find|und(o)*|kit(t(i|y)?)?o(w)?|thar(u)?(o)*w?|kittum(o)*|aya(k)*(um(o)*)?|full\smovie|any(one)|with\ssubtitle(s)?)`)

func (a *App) spellCheck(m *Msg) {
	cleaned := strings.TrimSpace(spellClean.ReplaceAllString(m.Text, ""))
	ctx, cancel := context.WithTimeout(a.ctx(), 10*time.Second)
	defer cancel()
	// 1) titles we really have, closest to the typo (no extra API call)
	titles := a.ownTitles(cleaned)
	// 2) otherwise IMDb suggestions
	if len(titles) == 0 {
		res, _ := poster.Suggest(ctx, cleaned)
		for _, r := range res {
			if r.Title != "" {
				titles = append(titles, r.Title)
			}
		}
	}
	var err error
	if err != nil || len(titles) == 0 {
		a.spellNotFound(m)
		return
	}
	mk := fmt.Sprintf("%d:%d", m.ChatID, m.ID)
	a.mu.Lock()
	a.spell[mk] = titles
	trimMap(a.spell, 250)
	a.mu.Unlock()
	var kb Keyboard
	for i, t := range titles {
		kb = append(kb, Row(CB(strings.TrimSpace(t), fmt.Sprintf("spol#%d#%d#%d", m.UserID, m.ID, i))))
	}
	a.rememberReq(m)
	kb = append(kb, reqButton(m.UserID, m.ID))
	kb = append(kb, Row(CB("✘ ᴄʟᴏsᴇ ✘", fmt.Sprintf("spol#%d#%d#close_spellcheck", m.UserID, m.ID))))
	id, err := a.T.Send(m.ChatID, "<b>Sᴘᴇʟʟɪɴɢ Mɪꜱᴛᴀᴋᴇ Bʀᴏ ‼️\n\nᴅᴏɴ'ᴛ ᴡᴏʀʀʏ 😊 Cʜᴏᴏꜱᴇ ᴛʜᴇ ᴄᴏʀʀᴇᴄᴛ ᴏɴᴇ ʙᴇʟᴏᴡ 👇</b>", kb, SendOpts{ReplyTo: m.ID})
	if err == nil {
		a.deleteLater(50*time.Second, m.ChatID, id)
	}
}

func (a *App) spellNotFound(m *Msg) {
	q := m.Text
	if r := []rune(strings.TrimSpace(q)); len(r) > 100 {
		q = string(r[:100])
	}
	kb := Keyboard{Row(CB("ENG", "esp"), CB("MAL", "msp"), CB("HIN", "hsp"), CB("TAM", "tsp"))}
	if strings.TrimSpace(q) != "" {
		kb = append(kb, Row(URL("🔍 ɢᴏᴏɢʟᴇ 🔎", "https://www.google.com/search?q="+url.QueryEscape(strings.TrimSpace(q)))))
	}
	if strings.TrimSpace(q) != "" {
		a.rememberReq(m)
		kb = append(kb, reqButton(m.UserID, m.ID))
	}
	if id, err := a.T.Send(m.ChatID, script.SpollNotFnd, kb, SendOpts{ReplyTo: m.ID}); err == nil {
		a.deleteLater(60*time.Second, m.ChatID, id)
	}
}

// cbSpell: spol#<user>#<origMsgID>#<index|close_spellcheck>
func (a *App) cbSpell(c *Cb) {
	p := strings.Split(c.Data, "#")
	if len(p) != 4 {
		return
	}
	user, _ := strconv.ParseInt(p[1], 10, 64)
	orig, _ := strconv.Atoi(p[2])
	if user != 0 && user != c.UserID {
		a.T.Answer(c.QueryID, "Search for Yourself🔎", true, "")
		return
	}
	if p[3] == "close_spellcheck" {
		_ = a.T.Delete(c.ChatID, c.MsgID)
		return
	}
	a.mu.Lock()
	titles := a.spell[fmt.Sprintf("%d:%d", c.ChatID, orig)]
	a.mu.Unlock()
	idx, _ := strconv.Atoi(p[3])
	if idx < 0 || idx >= len(titles) {
		a.T.Answer(c.QueryID, script.OldMes, true, "")
		return
	}
	movie := titles[idx]
	a.T.Answer(c.QueryID, script.ChkMovAlrt, false, "")
	origin := &Msg{ID: orig, ChatID: c.ChatID, Kind: c.Kind, UserID: user, UserName: c.UserName}
	if a.manualFilters(origin, movie) {
		return
	}
	files, next, total, err := db.Search(a.ctx(), strings.ToLower(movie), "", 10, 0)
	if err == nil && len(files) > 0 {
		a.autoFilter(nil, &spollData{Search: strings.ToLower(movie), Files: files, Next: next, Total: total, Origin: origin})
		_ = a.T.Delete(c.ChatID, c.MsgID)
		return
	}
	_ = a.T.Edit(c.ChatID, c.MsgID, script.MovNtFnd, nil)
	a.deleteLater(10*time.Second, c.ChatID, c.MsgID)
}

var (
	reHrefBare = regexp.MustCompile(`(?i)<a\s+href=([^\s"'>]+)\s*>`)
	reMDLink   = regexp.MustCompile(`\[([^\]\n]+)\]\((https?://[^)\s]+)\)`)
	reMDBold   = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
)

// fixTemplate makes a template Telegram-HTML safe: quotes bare href values
// (<a href=URL> -> <a href="URL">) and turns markdown links/bold into HTML.
func fixTemplate(tpl string) string {
	tpl = reHrefBare.ReplaceAllString(tpl, `<a href="$1">`)
	tpl = reMDLink.ReplaceAllString(tpl, `<a href="$2">$1</a>`)
	tpl = reMDBold.ReplaceAllString(tpl, `<b>$1</b>`)
	return tpl
}
