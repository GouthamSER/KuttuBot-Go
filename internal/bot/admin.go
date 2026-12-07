package bot

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
	"github.com/gotd/td/tgerr"
)

func (a *App) reply(m *Msg, html string) {
	_, _ = a.T.Send(m.ChatID, html, nil, SendOpts{ReplyTo: m.ID})
}

func (a *App) cmdStats(m *Msg) {
	id, _ := a.T.Send(m.ChatID, "<b>𝙰𝙲𝙲𝙴𝚂𝚂𝙸𝙽𝙶 𝚂𝚃𝙰𝚃𝚄𝚂 𝙳𝙴𝚃𝙰𝙸𝙻𝚂...</b>", nil, SendOpts{ReplyTo: m.ID})
	_ = a.T.Edit(m.ChatID, id, a.statusText(), nil)
}

func (a *App) cmdPing(m *Msg) {
	t0 := time.Now()
	id, _ := a.T.Send(m.ChatID, "<b>⚡ Pinging...</b>", nil, SendOpts{ReplyTo: m.ID})
	ms := float64(time.Since(t0).Microseconds()) / 1000
	q := "🔴 Slow"
	if ms < 100 {
		q = "🟢 Excellent"
	} else if ms < 300 {
		q = "🟡 Good"
	}
	_ = a.T.Edit(m.ChatID, id, fmt.Sprintf("<b>🏓 Pong!</b>\n\n<b>┌ Latency  :</b> <code>%.3f ms</code>\n<b>└ Quality  :</b> %s", ms, q), nil)
}

func (a *App) cmdRestart(m *Msg) {
	id, _ := a.T.Send(m.ChatID, "<b>🔄 Restarting Bot...</b>\n\n<blockquote>⏳ Please wait a moment.\nAll systems will be back online shortly.</blockquote>", nil, SendOpts{})
	_ = a.T.Edit(m.ChatID, id, "<b>✅ Bot Restarted Successfully!</b>\n\n<blockquote>🚀 All systems are back online.\nReady to serve you 💯</blockquote>", nil)
	go func() { time.Sleep(time.Second); os.Exit(0) }() // the container / process manager starts it again
}

func (a *App) cmdChannel(m *Msg) {
	txt := "📑 <b>Indexed channels/groups</b>\n"
	for _, ch := range a.C.Channels {
		t := a.T.ChatTitle(ch)
		if t == "" {
			t = fmt.Sprint(ch)
		}
		txt += "\n" + escape(t)
	}
	txt += fmt.Sprintf("\n\n<b>Total:</b> %d", len(a.C.Channels))
	a.sendLong(m, "Indexed channels.txt", txt)
}

// sendLong replies with text, or as a .txt file when it is too long.
func (a *App) sendLong(m *Msg, file, html string) {
	if len(html) < 4000 {
		a.reply(m, html)
		return
	}
	plain := stripHTML(html)
	_ = a.T.SendBytes(m.ChatID, file, []byte(plain), "")
}

func (a *App) cmdLogs(m *Msg) {
	b, err := os.ReadFile("TelegramBot.log")
	if err != nil {
		a.reply(m, escape(err.Error()))
		return
	}
	if len(b) > 5<<20 {
		b = b[len(b)-5<<20:]
	}
	_ = a.T.SendBytes(m.ChatID, "TelegramBot.log", b, "")
}

func (a *App) cmdDelete(m *Msg) {
	rep := a.T.Replied(m.ChatID, m.ReplyToID)
	if rep == nil || rep.Raw.Media == nil {
		a.reply(m, "Reply to file with /delete which you want to delete")
		return
	}
	if rep.Doc == nil {
		a.reply(m, "This is not supported file format")
		return
	}
	ctx := a.ctx()
	f := MediaOf(rep.Doc, "")
	if db.DeleteFiles(ctx, map[string]any{"_id": f.FileID}) > 0 {
		a.reply(m, "File is successfully deleted from database")
		return
	}
	if db.DeleteFiles(ctx, map[string]any{"file_name": f.FileName, "file_size": f.FileSize, "mime_type": f.MimeType}) > 0 ||
		db.DeleteFiles(ctx, map[string]any{"file_name": rep.Doc.Name, "file_size": f.FileSize, "mime_type": f.MimeType}) > 0 {
		a.reply(m, "File is successfully deleted from database")
		return
	}
	a.reply(m, "File not found in database")
}

func (a *App) cmdBroadcast(m *Msg) {
	if m.ReplyToID == 0 {
		a.reply(m, "Reply to a message with /broadcast")
		return
	}
	ctx := a.ctx()
	users, _ := db.AllUsers(ctx)
	sts, _ := a.T.Send(m.ChatID, "Broadcasting your messages...", nil, SendOpts{})
	start := time.Now()
	total := len(users)
	var done, success, blocked, deleted, failed int
	for _, u := range users {
		err := a.T.Copy(m.ChatID, m.ReplyToID, u.ID, false)
		switch {
		case err == nil:
			success++
		case tgerr.Is(err, "USER_IS_BLOCKED"):
			db.DeleteUser(ctx, u.ID)
			blocked++
		case tgerr.Is(err, "INPUT_USER_DEACTIVATED", "USER_DEACTIVATED"):
			db.DeleteUser(ctx, u.ID)
			deleted++
		default:
			failed++
		}
		done++
		time.Sleep(50 * time.Millisecond)
		if done%20 == 0 {
			_ = a.T.Edit(m.ChatID, sts, fmt.Sprintf("Broadcast in progress:\n\nTotal Users %d\nCompleted: %d / %d\nSuccess: %d\nBlocked: %d\nDeleted: %d", total, done, total, success, blocked, deleted), nil)
		}
	}
	_ = a.T.Edit(m.ChatID, sts, fmt.Sprintf("Broadcast Completed:\nCompleted in %s.\n\nTotal Users %d\nCompleted: %d / %d\nSuccess: %d\nBlocked: %d\nDeleted: %d\nFailed: %d",
		time.Since(start).Round(time.Second), total, done, total, success, blocked, deleted, failed), nil)
}

func (a *App) cmdUsers(m *Msg) {
	users, _ := db.AllUsers(a.ctx())
	out := "Users Saved In DB Are:\n\n"
	for _, u := range users {
		out += fmt.Sprintf("<a href=\"tg://user?id=%d\">%s</a>", u.ID, escape(u.Name))
		if u.BanStatus.IsBanned {
			out += "( Banned User )"
		}
		out += "\n"
	}
	a.sendLong(m, "users.txt", out)
}

func (a *App) cmdChats(m *Msg) {
	chats, _ := db.AllChats(a.ctx())
	out := "Chats Saved In DB Are:\n\n"
	for _, c := range chats {
		out += fmt.Sprintf("<b>Title:</b> <code>%s</code>\n<b>- ID:</b> <code>%d</code>", escape(c.Title), c.ID)
		if c.ChatStatus.IsDisabled {
			out += "( Disabled Chat )"
		}
		out += "\n"
	}
	a.sendLong(m, "chats.txt", out)
}

func splitReason(args string) (target, reason string) {
	t, r, _ := strings.Cut(args, " ")
	if strings.TrimSpace(r) == "" {
		r = "No reason Provided"
	}
	return t, strings.TrimSpace(r)
}

func (a *App) cmdBan(m *Msg, args string) {
	if args == "" {
		a.reply(m, "Give me a user id / username")
		return
	}
	t, reason := splitReason(args)
	id, name, err := a.T.ResolveUser(t)
	if err != nil {
		a.reply(m, "This is an invalid user, make sure ia have met him before.")
		return
	}
	if name == "" {
		name = t
	}
	ctx := a.ctx()
	if st := db.GetBanStatus(ctx, id); st.IsBanned {
		a.reply(m, fmt.Sprintf("%s is already banned\nReason: %s", mention(id, name), escape(st.BanReason)))
		return
	}
	db.BanUser(ctx, id, reason)
	state.BanUser(id)
	a.reply(m, "Successfully banned "+mention(id, name))
}

func (a *App) cmdUnban(m *Msg, args string) {
	if args == "" {
		a.reply(m, "Give me a user id / username")
		return
	}
	t, _ := splitReason(args)
	id, name, err := a.T.ResolveUser(t)
	if err != nil {
		a.reply(m, "This is an invalid user, make sure ia have met him before.")
		return
	}
	if name == "" {
		name = t
	}
	ctx := a.ctx()
	if st := db.GetBanStatus(ctx, id); !st.IsBanned {
		a.reply(m, mention(id, name)+" is not yet banned.")
		return
	}
	db.RemoveBan(ctx, id)
	state.UnbanUser(id)
	a.reply(m, "Successfully unbanned "+mention(id, name))
}

func (a *App) supportKB() Keyboard {
	return Keyboard{Row(URL("𝚂𝚄𝙿𝙿𝙾𝚁𝚃", "https://t.me/"+a.C.SupportChat))}
}

func (a *App) cmdLeave(m *Msg, args string) {
	if args == "" {
		a.reply(m, "Give me a chat id")
		return
	}
	var chat int64
	if _, err := fmt.Sscan(args, &chat); err != nil {
		a.reply(m, "Give Me A Valid Chat ID")
		return
	}
	_, _ = a.T.Send(chat, "<b>Hello Friends, \nMy admin has told me to leave from group so i go! If you wanna add me again contact my support group.</b>", a.supportKB(), SendOpts{})
	if err := a.T.Leave(chat); err != nil {
		a.reply(m, "Error - "+escape(err.Error()))
		return
	}
	a.reply(m, fmt.Sprintf("left the chat <code>%d</code>", chat))
}

func (a *App) cmdDisable(m *Msg, args string) {
	if args == "" {
		a.reply(m, "Give me a chat id")
		return
	}
	t, reason := splitReason(args)
	var chat int64
	if _, err := fmt.Sscan(t, &chat); err != nil {
		a.reply(m, "Give Me A Valid Chat ID")
		return
	}
	ctx := a.ctx()
	st := db.GetChat(ctx, chat)
	if st == nil {
		a.reply(m, "Chat Not Found In DB")
		return
	}
	if st.IsDisabled {
		a.reply(m, "This chat is already disabled:\nReason-<code> "+escape(st.Reason)+" </code>")
		return
	}
	db.DisableChat(ctx, chat, reason)
	state.BanChat(chat)
	a.reply(m, "Chat Successfully Disabled")
	_, _ = a.T.Send(chat, "<b>Hello Friends, \nMy admin has told me to leave from group so i go! If you wanna add me again contact my support group.</b>\nReason : <code>"+escape(reason)+"</code>", a.supportKB(), SendOpts{})
	_ = a.T.Leave(chat)
}

func (a *App) cmdEnable(m *Msg, args string) {
	if args == "" {
		a.reply(m, "Give me a chat id")
		return
	}
	var chat int64
	if _, err := fmt.Sscan(args, &chat); err != nil {
		a.reply(m, "Give Me A Valid Chat ID")
		return
	}
	ctx := a.ctx()
	st := db.GetChat(ctx, chat)
	if st == nil {
		a.reply(m, "Chat Not Found In DB !")
		return
	}
	if !st.IsDisabled {
		a.reply(m, "This chat is not yet disabled.")
		return
	}
	db.ReEnableChat(ctx, chat)
	state.UnbanChat(chat)
	a.reply(m, "Chat Successfully re-enabled")
}

func (a *App) cmdSetSkip(m *Msg, args string) {
	var n int
	if _, err := fmt.Sscan(args, &n); err != nil {
		if args == "" {
			a.reply(m, "Give me a skip number")
		} else {
			a.reply(m, "Skip number should be an integer.")
		}
		return
	}
	a.mu.Lock()
	a.skip = n
	a.mu.Unlock()
	a.reply(m, fmt.Sprintf("Successfully set SKIP number as %d", n))
}

func (a *App) cmdApprove(m *Msg, cmd string) {
	if m.Kind != KindPrivate {
		return
	}
	switch cmd {
	case "approve_on":
		a.autoApprove = true
		a.reply(m, "✅ Auto-approval has been <b>ENABLED</b>.")
	case "approve_off":
		a.autoApprove = false
		a.reply(m, "🚫 Auto-approval has been <b>DISABLED</b>.")
	case "welcome_on":
		a.welcomeDM = true
		a.reply(m, "👋 Welcome DM has been <b>ENABLED</b>.")
	case "welcome_off":
		a.welcomeDM = false
		a.reply(m, "🤫 Welcome DM has been <b>DISABLED</b>.")
	case "approve_status":
		on := func(b bool) string {
			if b {
				return "✅ ON"
			}
			return "❌ OFF"
		}
		a.reply(m, "⚙️ <b>Current Settings:</b>\n• Auto-Approval: "+on(a.autoApprove)+"\n• Welcome DM: "+on(a.welcomeDM))
	}
}

// OnJoinRequest approves chat join requests.
func (a *App) OnJoinRequest(j *JoinReq) {
	if !a.autoApprove {
		return
	}
	if err := a.T.ApproveJoin(j.ChatID, j.UserID); err != nil {
		a.logf("approve failed: %v", err)
		return
	}
	if a.welcomeDM {
		_, _ = a.T.Send(j.UserID, "🎉 You’ve been approved to join <b>"+escape(j.ChatTitle)+"</b>!\n\nEnjoy your stay 😄", nil, SendOpts{})
	}
}

// onService: the bot was added to a group, or someone joined.
func (a *App) onService(m *Msg) {
	ctx := a.ctx()
	if m.Kind != KindGroup || m.Service == nil {
		return
	}
	if inInts(m.Service.NewMembers, state.ME) {
		if db.GetChat(ctx, m.ChatID) == nil {
			by := "Anonymous"
			if m.Service.AddedBy != 0 {
				by = mention(m.Service.AddedBy, m.UserName)
			}
			a.sendLog(script.Fmt(script.LogTextG, m.ChatTitle, m.ChatID, a.T.MemberCount(m.ChatID), by))
			db.AddChat(ctx, m.ChatID, m.ChatTitle)
		}
		if state.IsBannedChat(m.ChatID) {
			_, _ = a.T.Send(m.ChatID, "<b>CHAT NOT ALLOWED 🐞\n\n𝙼𝚈 𝙰𝙳𝙼𝙸𝙽𝚂 𝙷𝙰𝚂 𝚁𝙴𝚂𝚃𝚁𝙸𝙲𝚃𝙴𝙳 𝙼𝙴 𝙵𝚁𝙾𝙼 𝚆𝙾𝚁𝙺𝙸𝙽𝙶 𝙷𝙴𝚁𝙴 !𝙸𝙵 𝚈𝙾𝚄 𝚆𝙰𝙽𝚃 𝚃𝙾 𝙺𝙽𝙾𝚆 𝙼𝙾𝚁𝙴 𝙰𝙱𝙾𝚄𝚃 𝙸𝚃 𝙲𝙾𝙽𝚃𝙰𝙲𝚃 𝙾𝚆𝙽𝙴𝚁...</b>", a.supportKB(), SendOpts{})
			_ = a.T.Leave(m.ChatID)
			return
		}
		_, _ = a.T.Send(m.ChatID, "<b>›› 𝚃𝙷𝙰𝙽𝙺𝚂 𝚃𝙾 𝙰𝙳𝙳 𝙼𝙴 𝚃𝙾 𝚈𝙾𝚄𝚁 𝙶𝚁𝙾𝚄𝙿. "+escape(m.ChatTitle)+" ❣️\n›› 𝙳𝙾𝙽'𝚃 𝙵𝙾𝚁𝙶𝙴𝚃 𝚃𝙾 𝙼𝙰𝙺𝙴 𝙼𝙴 𝙰𝙳𝙼𝙸𝙽.</b>",
			Keyboard{Row(URL("𝙷𝙾𝚆 𝚃𝙾 𝚄𝚂𝙴 𝙼𝙴", "https://t.me/"+state.UName+"?start=help"), URL("📢 UᎮDΛTΞS 📢", "https://t.me/wudixh1"))}, SendOpts{})
		return
	}
	if !state.GetSettings(ctx, m.ChatID).Welcome {
		return
	}
	a.mu.Lock()
	prev := a.welcomeMsg[m.ChatID]
	a.mu.Unlock()
	if prev != 0 {
		_ = a.T.Delete(m.ChatID, prev)
	}
	for _, u := range m.Service.NewMembers {
		id, err := a.T.Send(m.ChatID, "<b>ʜᴇʏ, "+mention(u, "friend")+" 👋🏻\nᴡᴇʟᴄᴏᴍᴇ ᴛᴏ ᴏᴜʀ ɢʀᴏᴜᴘ "+escape(m.ChatTitle)+"\n\nʏᴏᴜ ᴄᴀɴ ꜰɪɴᴅ ᴍᴏᴠɪᴇꜱ / ꜱᴇʀɪᴇꜱ / ᴀɴɪᴍᴇꜱ ᴇᴛᴄ. ꜰʀᴏᴍ ʜᴇʀᴇ.\nᴇɴᴊᴏʏ 😉</b>", nil, SendOpts{})
		if err == nil {
			a.mu.Lock()
			a.welcomeMsg[m.ChatID] = id
			a.mu.Unlock()
		}
	}
}

var _ = names.Size
