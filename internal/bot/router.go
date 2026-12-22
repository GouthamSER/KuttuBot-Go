package bot

import (
	"context"
	"strings"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
)

func inInts(list []int64, v int64) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// parseCmd splits "/cmd@bot arg arg" (also "." prefix). ok=false when not a command.
func parseCmd(text string) (cmd, args string, ok bool) {
	if len(text) < 2 || (text[0] != '/' && text[0] != '.') {
		return
	}
	first, rest, _ := strings.Cut(text[1:], " ")
	if i := strings.Index(first, "@"); i >= 0 {
		if !strings.EqualFold(first[i+1:], state.UName) {
			return "", "", false
		}
		first = first[:i]
	}
	if first == "" {
		return
	}
	return strings.ToLower(first), strings.TrimSpace(rest), true
}

// OnMessage is the entry point for every incoming message.
func (a *App) OnMessage(m *Msg) {
	defer func() {
		if r := recover(); r != nil {
			a.logf("panic in message handler: %v", r)
		}
	}()
	if m.Outgoing {
		return
	}
	// channel posts: index media
	if m.Kind == KindChannel {
		if m.Doc != nil && inInts(a.C.Channels, m.ChatID) {
			f := MediaOf(m.Doc, m.Caption)
			if ok, _ := db.SaveFile(a.ctx(), f); ok {
				a.logf("%s saved", f.FileName)
			}
		}
		return
	}
	if m.Service != nil {
		a.onService(m)
		return
	}
	// banned user / disabled chat
	if m.Kind == KindPrivate && state.IsBannedUser(m.UserID) {
		b := db.GetBanStatus(a.ctx(), m.UserID)
		_, _ = a.T.Send(m.ChatID, "Sorry Dude, You are Banned to use Me. \nBan Reason: "+escape(b.BanReason), nil, SendOpts{ReplyTo: m.ID})
		return
	}
	if m.Kind == KindGroup && state.IsBannedChat(m.ChatID) {
		a.disabledChat(m)
		return
	}

	cmd, args, isCmd := parseCmd(m.Text)
	if isCmd {
		if a.command(m, cmd, args) {
			return
		}
	}
	// forwarded channel message / t.me link -> index request (private, admin or any user)
	if m.Kind == KindPrivate && (m.FwdChatID != 0 || indexLink.MatchString(m.Text)) {
		a.sendForIndex(m)
		return
	}
	if m.Text != "" && !isCmd {
		a.giveFilter(m)
	}
}

func (a *App) disabledChat(m *Msg) {
	st := db.GetChat(a.ctx(), m.ChatID)
	reason := ""
	if st != nil {
		reason = st.Reason
	}
	id, _ := a.T.Send(m.ChatID, "CHAT NOT ALLOWED 🐞\n\nMy admins has restricted me from working here ! If you want to know more about it contact support..\nReason : <code>"+escape(reason)+"</code>.",
		Keyboard{Row(URL("𝚂𝚞𝚙𝚙𝚘𝚛𝚝", "https://t.me/"+a.C.SupportChat))}, SendOpts{})
	_ = id
	_ = a.T.Leave(m.ChatID)
}

func (a *App) adminOnly(m *Msg) bool {
	if !a.isAdmin(m.UserID) {
		return false
	}
	return true
}

// command runs a bot command; false when unknown.
func (a *App) command(m *Msg, cmd, args string) bool {
	adm := a.isAdmin(m.UserID)
	switch cmd {
	case "start":
		a.cmdStart(m, args)
	case "app":
		a.cmdApp(m)
	case "ping":
		a.cmdPing(m)
	case "id":
		a.cmdID(m, args)
	case "info":
		a.cmdInfo(m, args)
	case "imdb", "search":
		a.cmdIMDb(m, args)
	case "stats":
		a.cmdStats(m)
	case "request", "req":
		a.cmdRequest(m, args)
	case "usage":
		a.cmdUsage(m)
	case "mediainfo", "mi":
		a.cmdMediaInfo(m, args)
	case "movies":
		if m.Kind == KindPrivate {
			a.cmdMovies(m)
		}
	case "series":
		if m.Kind == KindPrivate {
			a.cmdSeries(m)
		}
	case "connect":
		a.cmdConnect(m, args)
	case "disconnect":
		a.cmdDisconnect(m)
	case "connections":
		if m.Kind == KindPrivate {
			a.cmdConnections(m)
		}
	case "settings":
		a.cmdSettings(m)
	case "set_template":
		a.cmdSetTemplate(m, args)
	case "filter", "add":
		a.cmdFilter(m, args)
	case "filters", "viewfilters":
		a.cmdFilters(m)
	case "del":
		a.cmdDel(m, args)
	case "delall":
		a.cmdDelAll(m)
	default:
		if !adm {
			return false
		}
		switch cmd {
		case "channel":
			a.cmdChannel(m)
		case "dbstats":
			a.cmdDBStats(m)
		case "logs":
			a.cmdLogs(m)
		case "delete":
			a.cmdDelete(m)
		case "deleteall":
			_, _ = a.T.Send(m.ChatID, "This will delete all indexed files.\nDo you want to continue??",
				Keyboard{Row(CB("YES", "autofilter_delete")), Row(CB("CANCEL", "close_data"))}, SendOpts{ReplyTo: m.ID})
		case "broadcast":
			a.cmdBroadcast(m)
		case "users":
			a.cmdUsers(m)
		case "chats":
			a.cmdChats(m)
		case "ban":
			a.cmdBan(m, args)
		case "unban":
			a.cmdUnban(m, args)
		case "leave":
			a.cmdLeave(m, args)
		case "disable":
			a.cmdDisable(m, args)
		case "enable":
			a.cmdEnable(m, args)
		case "setskip":
			a.cmdSetSkip(m, args)
		case "restart":
			a.cmdRestart(m)
		case "link":
			a.cmdLink(m, args)
		case "approve_on", "approve_off", "approve_status", "welcome_on", "welcome_off":
			a.cmdApprove(m, cmd)
		default:
			return false
		}
		return true
	}
	return true
}

// OnCallback is the entry point for every callback button press.
func (a *App) OnCallback(c *Cb) {
	defer func() {
		if r := recover(); r != nil {
			a.logf("panic in callback handler: %v", r)
		}
	}()
	d := c.Data
	switch {
	case strings.HasPrefix(d, "next"):
		a.cbNext(c)
	case strings.HasPrefix(d, "rq#"):
		a.cbRequestBtn(c)
	case strings.HasPrefix(d, "reqy#"), strings.HasPrefix(d, "reqn#"):
		a.cbRequest(c)
	case strings.HasPrefix(d, "spol"):
		a.cbSpell(c)
	case strings.HasPrefix(d, "languages#"):
		a.cbLanguages(c)
	case strings.HasPrefix(d, "fl#"):
		a.cbFilterApply(c, false)
	case strings.HasPrefix(d, "qualities#"):
		a.cbQualities(c)
	case strings.HasPrefix(d, "fq#"):
		a.cbFilterApply(c, true)
	case strings.HasPrefix(d, "selst#"):
		a.cbSelStart(c)
	case strings.HasPrefix(d, "tick#"):
		a.cbTick(c)
	case strings.HasPrefix(d, "selback#"):
		a.cbSelBack(c)
	case strings.HasPrefix(d, "sendall#"):
		a.cbSendAll(c)
	case strings.HasPrefix(d, "deln#"):
		a.cbDeleteNow(c)
	case strings.HasPrefix(d, "index"):
		a.cbIndex(c)
	case strings.HasPrefix(d, "imdb"):
		a.cbIMDb(c)
	case strings.HasPrefix(d, "setgs"):
		a.cbSettings(c)
	case d == "autofilter_delete":
		a.cbDeleteAll(c)
	case strings.HasPrefix(d, "file"):
		a.cbFile(c)
	case strings.HasPrefix(d, "checksub"):
		a.cbCheckSub(c)
	default:
		a.cbGeneral(c)
	}
}

func (a *App) cbDeleteNow(c *Cb) {
	p := strings.Split(c.Data, "#")
	if len(p) != 3 {
		return
	}
	var chat int64
	var id int
	scanInt(p[1], &chat)
	scanInt(p[2], &id)
	if c.UserID != chat {
		a.T.Answer(c.QueryID, "Not your file!", true, "")
		return
	}
	_ = a.T.Delete(chat, id)
	_ = a.T.Edit(c.ChatID, c.MsgID, "<b>✅ Yᴏᴜʀ File ɪs sᴜᴄᴄᴇssғᴜʟʟʏ ᴅᴇʟᴇᴛᴇᴅ</b>", nil)
	a.T.Answer(c.QueryID, "Deleted ✅", false, "")
}

// cbFile: file#<id> / filep#<id> / files#<id> — send in PM, or open the bot with a deep link.
func (a *App) cbFile(c *Cb) {
	ident, fid, ok := strings.Cut(c.Data, "#")
	if !ok {
		return
	}
	ctx := a.ctx()
	f := db.FileDetails(ctx, fid)
	if f == nil {
		a.T.Answer(c.QueryID, "No such file exist.", false, "")
		return
	}
	link := "https://t.me/" + state.UName + "?start=" + ident + "_" + fid
	s := state.GetSettings(ctx, c.ChatID)
	if a.C.AuthChannel != "" && !a.T.IsSubscribed(a.C.AuthChannel, c.UserID) {
		a.T.Answer(c.QueryID, "", false, link)
		return
	}
	if s.BotPM {
		a.T.Answer(c.QueryID, "", false, link)
		return
	}
	id, err := a.T.SendCached(c.UserID, f.FileID, a.caption(f), nil, SendOpts{Protect: ident == "filep"})
	if err != nil {
		if strings.Contains(err.Error(), "USER_IS_BLOCKED") {
			a.T.Answer(c.QueryID, "Unblock the bot mahn !", true, "")
			return
		}
		a.T.Answer(c.QueryID, "", false, link)
		return
	}
	a.T.Answer(c.QueryID, "Already Sent In your Pm", true, "")
	go a.autoDeleteFile(c.UserID, id, a.C.AutoDeleteTime)
}

func (a *App) cbCheckSub(c *Cb) {
	if a.C.AuthChannel != "" && !a.T.IsSubscribed(a.C.AuthChannel, c.UserID) {
		a.T.Answer(c.QueryID, "I Like Your Smartness, But Don't Be Oversmart 😒", true, "")
		return
	}
	ident, fid, _ := strings.Cut(c.Data, "#")
	f := db.FileDetails(a.ctx(), fid)
	if f == nil {
		a.T.Answer(c.QueryID, "No such file exist.", false, "")
		return
	}
	a.T.Answer(c.QueryID, "", false, "")
	id, err := a.T.SendCached(c.UserID, f.FileID, a.caption(f), nil, SendOpts{Protect: ident == "checksubp"})
	if err == nil {
		go a.autoDeleteFile(c.UserID, id, a.C.AutoDeleteTime)
	}
}

func (a *App) cbDeleteAll(c *Cb) {
	db.DeleteFiles(a.ctx(), map[string]any{})
	a.T.Answer(c.QueryID, "Piracy Is Crime", false, "")
	_ = a.T.Edit(c.ChatID, c.MsgID, "Succesfully Deleted All The Indexed Files.", nil)
}

func (a *App) withTimeout() (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.ctx(), 30*time.Second)
}

var _ = script.StartTxt
