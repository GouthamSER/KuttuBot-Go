package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
)

// ── /dbstats + low-space watch ────────────────────────────────────────────────
func mb(b int64) float64 { return float64(b) / (1024 * 1024) }

func (a *App) dbStatsText(ctx context.Context) string {
	u, ok := db.DBUsage(ctx)
	if !ok {
		return "❌ Could not read database stats."
	}
	files, users, chats := db.TotalFiles(ctx), db.TotalUsers(ctx), db.TotalChats(ctx)
	quota := a.C.DBQuotaMB
	free := quota - int64(mb(u.Used()))
	bar := ""
	pct := 0
	if quota > 0 {
		pct = int(mb(u.Used()) * 100 / float64(quota))
		if pct > 100 {
			pct = 100
		}
		n := pct / 10
		bar = strings.Repeat("█", n) + strings.Repeat("░", 10-n)
	}
	warn := ""
	if free < a.C.DBWarnMB {
		warn = "\n\n⚠️ <b>Low space!</b> Time to add a 2nd database or clean files."
	}
	return fmt.Sprintf("<b>🗄 Database Stats</b>\n\n<b>📁 Files:</b> <code>%d</code>\n<b>👤 Users:</b> <code>%d</code>\n<b>👥 Chats:</b> <code>%d</code>\n\n"+
		"<b>💾 Data:</b> <code>%.1f MB</code>\n<b>📦 Storage:</b> <code>%.1f MB</code>\n<b>🔎 Indexes:</b> <code>%.1f MB</code>\n\n"+
		"<b>Used:</b> <code>%.1f / %d MB</code>\n<code>%s %d%%</code>\n<b>🟢 Free:</b> <code>%d MB</code>%s",
		files, users, chats, mb(u.Data), mb(u.Storage), mb(u.Index), mb(u.Used()), quota, bar, pct, free, warn)
}

func (a *App) cmdDBStats(m *Msg) {
	ctx, cancel := context.WithTimeout(a.ctx(), 30*time.Second)
	defer cancel()
	a.reply(m, a.dbStatsText(ctx))
}

// dbWatch checks free space every 6 hours and warns once per day while low.
func (a *App) dbWatch() {
	var last time.Time
	for {
		time.Sleep(6 * time.Hour)
		ctx, cancel := context.WithTimeout(a.ctx(), 30*time.Second)
		u, ok := db.DBUsage(ctx)
		cancel()
		if !ok {
			continue
		}
		free := a.C.DBQuotaMB - int64(mb(u.Used()))
		if free >= a.C.DBWarnMB || time.Since(last) < 20*time.Hour {
			continue
		}
		last = time.Now()
		ctx2, c2 := context.WithTimeout(a.ctx(), 30*time.Second)
		txt := a.dbStatsText(ctx2)
		c2()
		if a.C.LogChannel != 0 {
			a.sendLog(txt)
			continue
		}
		for _, id := range a.C.Admins {
			_, _ = a.T.Send(id, txt, nil, SendOpts{})
		}
	}
}

// ── /request ──────────────────────────────────────────────────────────────────
func (a *App) cmdRequest(m *Msg, args string) {
	args = strings.TrimSpace(args)
	if args == "" {
		a.reply(m, "<b>Usage:</b> <code>/request Movie Name Year</code>")
		return
	}
	_, note := a.submitRequest(m.ChatID, m.ID, m.UserID, m.UserName, m.ChatTitle, args)
	a.reply(m, note)
}

// submitRequest posts a request to REQUEST_CHANNEL. Returns (ok, message for the user).
func (a *App) submitRequest(chatID int64, msgID int, userID int64, userName, chatTitle, name string) (bool, string) {
	name = strings.TrimSpace(name)
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	ch := a.C.RequestChannel
	if ch == 0 {
		return false, "❌ Requests are not enabled. Ask the admin to set <code>REQUEST_CHANNEL</code>."
	}
	key := fmt.Sprintf("req:%d", userID)
	a.mu.Lock()
	if a.reqLast == nil {
		a.reqLast = map[string]time.Time{}
	}
	if t, ok := a.reqLast[key]; ok && time.Since(t) < time.Minute {
		a.mu.Unlock()
		return false, "⏳ Wait a minute before sending another request."
	}
	a.reqLast[key] = time.Now()
	a.mu.Unlock()

	txt := fmt.Sprintf("<b>📥 New Request</b>\n\n<b>🎬 Name:</b> <code>%s</code>\n<b>👤 By:</b> %s (<code>%d</code>)\n<b>💬 From:</b> %s",
		escape(name), mention(userID, userName), userID, escape(orStr(chatTitle, "Private chat")))
	kb := Keyboard{Row(
		CB("✅ Added", fmt.Sprintf("reqy#%d#%d#%d", userID, chatID, msgID)),
		CB("❌ Not available", fmt.Sprintf("reqn#%d#%d#%d", userID, chatID, msgID)),
	)}
	if _, err := a.T.Send(ch, txt, kb, SendOpts{}); err != nil {
		a.logf("request send failed: %v", err)
		return false, "❌ Could not send your request. Try again later."
	}
	return true, "✅ Request sent to admins. You will get a message when it is added."
}

// cbRequestBtn handles the "📥 Request" button under spell-check / not-found:  rq#<user>#<origMsgID>
func (a *App) cbRequestBtn(c *Cb) {
	p := strings.Split(c.Data, "#")
	if len(p) != 3 {
		return
	}
	user, _ := strconv.ParseInt(p[1], 10, 64)
	orig, _ := strconv.Atoi(p[2])
	if user != 0 && user != c.UserID {
		a.T.Answer(c.QueryID, "Request for yourself 🙂", true, "")
		return
	}
	a.mu.Lock()
	q := a.reqQ[fmt.Sprintf("%d:%d", c.ChatID, orig)]
	a.mu.Unlock()
	if q == "" {
		a.T.Answer(c.QueryID, "Too old. Send the name again or use /request Name", true, "")
		return
	}
	ok, note := a.submitRequest(c.ChatID, orig, c.UserID, c.UserName, c.ChatTitle, q)
	a.T.Answer(c.QueryID, stripHTML(note), true, "")
	if ok {
		_ = a.T.Delete(c.ChatID, c.MsgID)
	}
}

// rememberReq stores the searched text so the Request button can use it.
func (a *App) rememberReq(m *Msg) {
	q := strings.TrimSpace(spellClean.ReplaceAllString(m.Text, ""))
	if q == "" {
		q = strings.TrimSpace(m.Text)
	}
	a.mu.Lock()
	if a.reqQ == nil {
		a.reqQ = map[string]string{}
	}
	a.reqQ[fmt.Sprintf("%d:%d", m.ChatID, m.ID)] = q
	trimMap(a.reqQ, 250)
	a.mu.Unlock()
}

func reqButton(userID int64, msgID int) []Btn {
	return Row(CB("📥 Request this movie", fmt.Sprintf("rq#%d#%d", userID, msgID)))
}

func orStr(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func (a *App) cbRequest(c *Cb) {
	if !a.isAdmin(c.UserID) {
		a.T.Answer(c.QueryID, "Only admins can do this.", true, "")
		return
	}
	p := strings.Split(c.Data, "#")
	if len(p) != 4 {
		return
	}
	uid, _ := strconv.ParseInt(p[1], 10, 64)
	chat, _ := strconv.ParseInt(p[2], 10, 64)
	mid, _ := strconv.Atoi(p[3])
	done := p[0] == "reqy"
	status := "✅ <b>Marked as added</b>"
	note := "✅ Your request has been <b>added</b>. Search for it now!"
	if !done {
		status = "❌ <b>Marked as not available</b>"
		note = "❌ Sorry, your request is <b>not available</b> right now."
	}
	_ = a.T.Edit(c.ChatID, c.MsgID, "<b>📥 Request closed</b>\n\n"+status+" by "+mention(c.UserID, c.UserName), nil)
	a.T.Answer(c.QueryID, "Done", false, "")
	if _, err := a.T.Send(uid, note, nil, SendOpts{}); err != nil && chat != 0 {
		_, _ = a.T.Send(chat, mention(uid, "User")+" "+note, nil, SendOpts{ReplyTo: mid})
	}
}

// ── fuzzy fallback for the spell check ───────────────────────────────────────
// ownTitles returns close titles that really exist in our DB, each with files.
func (a *App) ownTitles(query string) []string {
	ctx, cancel := context.WithTimeout(a.ctx(), 8*time.Second)
	defer cancel()
	p := names.Parse(query)
	q := query
	if strings.TrimSpace(p.Title) != "" {
		q = p.Title
	}
	ts := db.FuzzyTitles(ctx, q, 4)
	for i, t := range ts {
		w := strings.Fields(t)
		for j := range w {
			r := []rune(w[j])
			r[0] = unicode.ToUpper(r[0])
			w[j] = string(r)
		}
		ts[i] = strings.Join(w, " ")
	}
	return ts
}
