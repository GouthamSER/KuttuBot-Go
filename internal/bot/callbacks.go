package bot

import (
	"fmt"
	"strings"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
)

func (a *App) screen(c *Cb, text string, kb Keyboard) {
	if err := a.T.Edit(c.ChatID, c.MsgID, text, kb); err != nil && err != ErrNotModified {
		a.logf("edit screen: %v", err)
	}
	a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
}

func back(to string) Keyboard { return Keyboard{Row(CB("👩‍🦯 Back", to))} }

func (a *App) statusText() string {
	ctx := a.ctx()
	total, users, chats, size := db.TotalFiles(ctx), db.TotalUsers(ctx), db.TotalChats(ctx), db.DBSize(ctx)
	return script.Fmt(script.StatusTxt, total, users, chats, names.Size(size), names.Size(536870912-size))
}

// cbGeneral = the big if/elif of the old cb_handler (help screens, connections, alerts).
func (a *App) cbGeneral(c *Cb) {
	ctx := a.ctx()
	d := c.Data
	me := mention(c.UserID, c.UserName)
	switch d {
	case "close_data":
		_ = a.T.Delete(c.ChatID, c.MsgID)
	case "pages":
		a.T.Answer(c.QueryID, "", false, "")
	case "esp":
		a.T.Answer(c.QueryID, stripHTML(script.EngSpell), true, "")
	case "msp":
		a.T.Answer(c.QueryID, stripHTML(script.MalSpell), true, "")
	case "hsp":
		a.T.Answer(c.QueryID, stripHTML(script.HinSpell), true, "")
	case "tsp":
		a.T.Answer(c.QueryID, stripHTML(script.TamSpell), true, "")
	case "start":
		a.screen(c, script.Fmt(script.StartTxt, me, state.UName, state.BName), a.homeKeyboard(false))
	case "help":
		a.screen(c, script.Fmt(script.HelpTxt, me), Keyboard{
			Row(CB("Manual Filter", "manuelfilter"), CB("Auto Filter", "autofilter")),
			Row(CB("Connection", "coct"), CB("Extra Mods", "extra")),
			Row(CB("🏠 Home", "start"), CB("🔮 Status", "stats")),
		})
	case "about":
		a.screen(c, script.Fmt(script.AboutTxt, state.BName), back("start"))
	case "source":
		a.screen(c, script.SourceTxt, back("about"))
	case "dmca":
		a.screen(c, script.DmcaTxt, Keyboard{Row(CB("⟸ Bᴀᴄᴋ", "start"))})
	case "manuelfilter":
		a.screen(c, script.ManuelfilterTxt, Keyboard{Row(CB("👩‍🦯 Back", "help"), CB("⏹️ Buttons", "button"))})
	case "button":
		a.screen(c, script.ButtonTxt, back("manuelfilter"))
	case "autofilter":
		a.screen(c, script.AutofilterTxt, back("help"))
	case "coct":
		a.screen(c, script.ConnectionTxt, back("help"))
	case "extra":
		a.screen(c, script.ExtramodTxt, Keyboard{Row(CB("👩‍🦯 Back", "help"), CB("👮‍♂️ Admin", "admin"))})
	case "admin":
		a.screen(c, script.AdminTxt, back("extra"))
	case "stats", "rfrsh":
		if d == "rfrsh" {
			a.T.Answer(c.QueryID, "Fetching MongoDb DataBase", false, "")
		}
		if err := a.T.Edit(c.ChatID, c.MsgID, a.statusText(), Keyboard{Row(CB("👩‍🦯 Back", "help"), CB("♻️", "rfrsh"))}); err != nil && err != ErrNotModified {
			a.logf("stats: %v", err)
		}
		if d == "stats" {
			a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
		}
	case "delallconfirm":
		a.cbDelAllConfirm(c)
	case "delallcancel":
		_ = a.T.Delete(c.ChatID, c.MsgID)
	case "backcb":
		a.connList(c)
	default:
		switch {
		case strings.HasPrefix(d, "groupcb:"):
			a.cbGroup(c)
		case strings.HasPrefix(d, "connectcb:"), strings.HasPrefix(d, "disconnect:"), strings.HasPrefix(d, "deletecb:"):
			a.cbConnAction(c)
		case strings.HasPrefix(d, "alertmessage:"):
			a.cbAlert(c)
		default:
			a.T.Answer(c.QueryID, "", false, "")
		}
	}
	_ = ctx
}

func stripHTML(s string) string {
	t, _ := stripTags(s)
	return t
}

// ── connections ────────────────────────────────────────────────────────────────
func (a *App) connList(c *Cb) {
	ctx := a.ctx()
	ids := db.AllConnections(ctx, c.UserID)
	if ids == nil {
		_ = a.T.Edit(c.ChatID, c.MsgID, "There are no active connections!! Connect to some groups first.", nil)
		a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
		return
	}
	var kb Keyboard
	for _, g := range ids {
		title := a.T.ChatTitle(g)
		if title == "" {
			continue
		}
		act := ""
		if db.IfActive(ctx, c.UserID, g) {
			act = " - ACTIVE"
		}
		kb = append(kb, Row(CB(title+act, fmt.Sprintf("groupcb:%d:%s", g, act))))
	}
	if len(kb) > 0 {
		_ = a.T.Edit(c.ChatID, c.MsgID, "Your connected group details ;\n\n", kb)
	}
	a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
}

func (a *App) cbGroup(c *Cb) {
	p := strings.SplitN(c.Data, ":", 3)
	if len(p) < 3 {
		return
	}
	var g int64
	scanInt(p[1], &g)
	title := a.T.ChatTitle(g)
	stat, cb := "CONNECT", "connectcb"
	if p[2] != "" {
		stat, cb = "DISCONNECT", "disconnect"
	}
	_ = a.T.Edit(c.ChatID, c.MsgID, fmt.Sprintf("Group Name : <b>%s</b>\nGroup ID : <code>%d</code>", escape(title), g), Keyboard{
		Row(CB(stat, fmt.Sprintf("%s:%d", cb, g)), CB("DELETE", fmt.Sprintf("deletecb:%d", g))),
		Row(CB("BACK", "backcb")),
	})
	a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
}

func (a *App) cbConnAction(c *Cb) {
	ctx := a.ctx()
	kind, gs, _ := strings.Cut(c.Data, ":")
	var g int64
	scanInt(gs, &g)
	title := a.T.ChatTitle(g)
	var text string
	switch kind {
	case "connectcb":
		text = "Some error occurred!!"
		if db.MakeActive(ctx, c.UserID, g) {
			text = "Connected to <b>" + escape(title) + "</b>"
		}
	case "disconnect":
		text = "Some error occurred!!"
		if db.MakeInactive(ctx, c.UserID) {
			text = "Disconnected from <b>" + escape(title) + "</b>"
		}
	case "deletecb":
		text = "Some error occurred!!"
		if db.DeleteConnection(ctx, c.UserID, g) {
			text = "Successfully deleted connection"
		}
	}
	_ = a.T.Edit(c.ChatID, c.MsgID, text, nil)
	a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
}

func (a *App) cbAlert(c *Cb) {
	p := strings.SplitN(c.Data, ":", 3)
	if len(p) != 3 {
		return
	}
	var i int
	scanInt(p[1], &i)
	f := db.FindFilter(a.ctx(), c.ChatID, p[2])
	if f == nil || f.Alert == "" || f.Alert == "None" {
		return
	}
	alerts := parsePyList(f.Alert)
	if i < 0 || i >= len(alerts) {
		return
	}
	txt := strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(alerts[i])
	a.T.Answer(c.QueryID, txt, true, "")
}

func (a *App) cbDelAllConfirm(c *Cb) {
	ctx := a.ctx()
	grp, title, ok := a.targetGroup(c.UserID, c.ChatID, c.Kind, c.ChatTitle)
	if !ok {
		_ = a.T.Edit(c.ChatID, c.MsgID, "I'm not connected to any groups!\nCheck /connections or connect to any groups", nil)
		a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
		return
	}
	if a.T.Role(grp, c.UserID) == "owner" || a.isAdmin(c.UserID) {
		if db.DeleteAllFilters(ctx, grp) {
			_ = a.T.Edit(c.ChatID, c.MsgID, "All filters from "+escape(title)+" has been removed", nil)
		} else {
			_ = a.T.Edit(c.ChatID, c.MsgID, "Nothing to remove in "+escape(title)+"!", nil)
		}
		return
	}
	a.T.Answer(c.QueryID, "You need to be Group Owner or an Auth User to do that!", true, "")
}

// targetGroup = the group a command applies to: this chat in groups, the active connection in PM.
func (a *App) targetGroup(user, chat int64, kind ChatKind, title string) (int64, string, bool) {
	if kind == KindGroup {
		return chat, title, true
	}
	g := db.ActiveConnection(a.ctx(), user)
	if g == 0 {
		return 0, "", false
	}
	t := a.T.ChatTitle(g)
	if t == "" {
		return 0, "", false
	}
	return g, t, true
}

// ── settings ───────────────────────────────────────────────────────────────────
func settingsKeyboard(s db.Settings, grp int64) Keyboard {
	row := func(label, key string, on bool, onTxt, offTxt string) []Btn {
		data := fmt.Sprintf("setgs#%s#%v#%d", key, on, grp)
		t := offTxt
		if on {
			t = onTxt
		}
		return Row(CB(label, data), CB(t, data))
	}
	return Keyboard{
		row("Filter Button", "button", s.Button, "Single", "Double"),
		row("Bot PM", "botpm", s.BotPM, "✅ Yes", "❌ No"),
		row("File Secure", "file_secure", s.FileSecure, "✅ Yes", "❌ No"),
		row("IMDB", "imdb", s.IMDB, "✅ Yes", "❌ No"),
		row("Spell Check", "spell_check", s.SpellCheck, "✅ Yes", "❌ No"),
		row("Welcome", "welcome", s.Welcome, "✅ Yes", "❌ No"),
	}
}

func (a *App) groupAdminCheck(m *Msg) (int64, string, bool) {
	if m.UserID == 0 {
		_, _ = a.T.Send(m.ChatID, fmt.Sprintf("You are anonymous admin. Use /connect %d in PM", m.ChatID), nil, SendOpts{ReplyTo: m.ID})
		return 0, "", false
	}
	if m.Kind == KindPrivate {
		g := db.ActiveConnection(a.ctx(), m.UserID)
		if g == 0 {
			_, _ = a.T.Send(m.ChatID, "I'm not connected to any groups!", nil, SendOpts{ReplyTo: m.ID})
			return 0, "", false
		}
		t := a.T.ChatTitle(g)
		if t == "" {
			_, _ = a.T.Send(m.ChatID, "Make sure I'm present in your group!!", nil, SendOpts{ReplyTo: m.ID})
			return 0, "", false
		}
		if !a.T.IsAdmin(g, m.UserID) && !a.isAdmin(m.UserID) {
			return 0, "", false
		}
		return g, t, true
	}
	if !a.T.IsAdmin(m.ChatID, m.UserID) && !a.isAdmin(m.UserID) {
		return 0, "", false
	}
	return m.ChatID, m.ChatTitle, true
}

func (a *App) cmdSettings(m *Msg) {
	g, title, ok := a.groupAdminCheck(m)
	if !ok {
		return
	}
	s := state.GetSettings(a.ctx(), g)
	_, _ = a.T.Send(m.ChatID, "<b>Change Your Settings for "+escape(title)+" As Your Wish ⚙</b>", settingsKeyboard(s, g), SendOpts{ReplyTo: m.ID, NoPreview: true})
}

func (a *App) cmdSetTemplate(m *Msg, args string) {
	g, title, ok := a.groupAdminCheck(m)
	if !ok {
		return
	}
	if args == "" {
		_, _ = a.T.Send(m.ChatID, "No Input!!", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	state.SaveSetting(a.ctx(), g, func(s *db.Settings) { s.Template = args })
	_, _ = a.T.Send(m.ChatID, "Successfully changed template for "+escape(title)+" to\n\n"+escape(args), nil, SendOpts{ReplyTo: m.ID})
}

func (a *App) cbSettings(c *Cb) {
	p := strings.Split(c.Data, "#")
	if len(p) != 4 {
		return
	}
	var grp int64
	scanInt(p[3], &grp)
	active := db.ActiveConnection(a.ctx(), c.UserID)
	if c.Kind == KindGroup {
		active = c.ChatID
	}
	if grp != active {
		_ = a.T.Edit(c.ChatID, c.MsgID, "Your Active Connection Has Been Changed. Go To /settings.", nil)
		a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
		return
	}
	nv := p[2] != "True" && p[2] != "true"
	state.SaveSetting(a.ctx(), grp, func(s *db.Settings) {
		switch p[1] {
		case "button":
			s.Button = nv
		case "botpm":
			s.BotPM = nv
		case "file_secure":
			s.FileSecure = nv
		case "imdb":
			s.IMDB = nv
		case "spell_check":
			s.SpellCheck = nv
		case "welcome":
			s.Welcome = nv
		}
	})
	s := state.GetSettings(a.ctx(), grp)
	a.editMarkup(c, settingsKeyboard(s, grp))
	a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
}
