package bot

import (
	"encoding/base64"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
)

func (a *App) homeKeyboard(withApp bool) Keyboard {
	kb := Keyboard{
		Row(URL("🎉 𝗔𝗱𝗱 𝗠𝗲 𝗧𝗼 𝗬𝗼𝘂𝗿 𝗚𝗿𝗼𝘂𝗽𝘀 🎉", "http://t.me/"+state.UName+"?startgroup=true")),
		Row(CB("🛠️ ʜᴇʟᴘ", "help"), CB("🛡️ ᴀʙᴏᴜᴛ", "about")),
		Row(CB("✔ DMCA", "dmca")),
	}
	if withApp && a.C.MiniappURL != "" {
		kb = append(Keyboard{Row(Btn{Text: "🎬 Open Mini App", WebApp: a.C.MiniappURL})}, kb...)
	}
	return kb
}

func (a *App) pic() string {
	if len(a.C.Pics) == 0 {
		return ""
	}
	return a.C.Pics[rand.Intn(len(a.C.Pics))]
}

func (a *App) sendHome(chat int64, userName string, userID int64, withApp bool) {
	text := script.Fmt(script.StartTxt, mention(userID, userName), state.UName, state.BName)
	if p := a.pic(); p != "" {
		if _, err := a.T.SendPhoto(chat, p, text, a.homeKeyboard(withApp), SendOpts{}); err == nil {
			return
		}
	}
	_, _ = a.T.Send(chat, text, a.homeKeyboard(withApp), SendOpts{})
}

// cmdApp: /app
func (a *App) cmdApp(m *Msg) {
	if m.Kind != KindPrivate {
		return
	}
	if a.C.MiniappURL == "" {
		_, _ = a.T.Send(m.ChatID, "Mini app not configured. Set MINIAPP_URL (public https url of the bot).", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	_, _ = a.T.Send(m.ChatID, "🎬 <b>Search, tick files and send them to PM in one tap.</b>",
		Keyboard{Row(Btn{Text: "🎬 Open Mini App", WebApp: a.C.MiniappURL})}, SendOpts{ReplyTo: m.ID})
}

// cmdStart: /start and every deep link.
func (a *App) cmdStart(m *Msg, args string) {
	ctx := a.ctx()
	if m.Kind != KindPrivate {
		kb := Keyboard{Row(URL("ℹ️ 𝙷𝚎𝚕𝚙", "https://t.me/"+state.UName+"?start=help"))}
		who := m.ChatTitle
		if m.UserID != 0 {
			who = mention(m.UserID, m.UserName)
		}
		_, _ = a.T.Send(m.ChatID, script.Fmt(script.StartTxt, who, state.UName, state.BName), kb, SendOpts{ReplyTo: m.ID})
		time.Sleep(2 * time.Second)
		if db.GetChat(ctx, m.ChatID) == nil {
			a.sendLog(script.Fmt(script.LogTextG, m.ChatTitle, m.ChatID, a.T.MemberCount(m.ChatID), "Unknown"))
			db.AddChat(ctx, m.ChatID, m.ChatTitle)
		}
		return
	}
	if !db.IsUserExist(ctx, m.UserID) {
		db.AddUser(ctx, m.UserID, m.UserName)
		a.sendLog(script.Fmt(script.LogTextP, m.UserID, mention(m.UserID, m.UserName)))
	}
	if args == "" {
		a.sendHome(m.ChatID, m.UserName, m.UserID, true)
		return
	}

	// force-subscribe
	if a.C.AuthChannel != "" && !a.T.IsSubscribed(a.C.AuthChannel, m.UserID) {
		var chID int64
		fmt.Sscan(a.C.AuthChannel, &chID)
		link, err := a.T.InviteLink(chID)
		if err != nil {
			a.logf("force-sub invite link failed (is the bot admin in AUTH_CHANNEL?): %v", err)
			return
		}
		kb := Keyboard{Row(URL("🤖 Join Updates Channel", link))}
		if args != "subscribe" {
			kk, fid, ok := strings.Cut(args, "_")
			if ok && kk != "wf" {
				pre := "checksub"
				if kk == "filep" {
					pre = "checksubp"
				}
				kb = append(kb, Row(CB(" 🔄 Try Again", pre+"#"+fid)))
			} else {
				kb = append(kb, Row(URL(" 🔄 Try Again", "https://t.me/"+state.UName+"?start="+args)))
			}
		}
		_, _ = a.T.Send(m.UserID, "<b>Please Join My Updates Channel to use this Bot!</b>", kb, SendOpts{})
		return
	}

	switch {
	case strings.HasPrefix(args, "getfile"):
		if _, s, ok := strings.Cut(args, "-"); ok {
			a.autoFilter(&Msg{ID: m.ID, ChatID: m.ChatID, Kind: m.Kind, UserID: m.UserID, UserName: m.UserName, Text: strings.ReplaceAll(s, "-", " ")}, nil)
		}
		return
	case args == "subscribe" || args == "error" || args == "okay" || args == "help":
		a.sendHome(m.ChatID, m.UserName, m.UserID, false)
		return
	case strings.HasPrefix(args, "wf_"):
		fid := db.ResolveToken(ctx, strings.TrimPrefix(args, "wf_"))
		if fid == "" {
			_, _ = a.T.Send(m.ChatID, "❌ This link expired. Open the website again and pick the file.", nil, SendOpts{ReplyTo: m.ID})
			return
		}
		args = "file_" + fid
	}

	if strings.HasPrefix(args, "BATCH-") {
		a.sendBatch(m, strings.TrimPrefix(args, "BATCH-"))
		return
	}
	if strings.HasPrefix(args, "DSTORE-") {
		a.sendDStore(m, strings.TrimPrefix(args, "DSTORE-"))
		return
	}

	pre, fileID, ok := strings.Cut(args, "_")
	if !ok {
		fileID, pre = args, ""
	}
	f := db.FileDetails(ctx, fileID)
	if f == nil {
		_, _ = a.T.Send(m.ChatID, "No such file exist.", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	id, err := a.T.SendCached(m.UserID, f.FileID, a.caption(f), nil, SendOpts{Protect: pre == "filep"})
	if err != nil {
		a.logf("start: send file failed: %v", err)
		_, _ = a.T.Send(m.ChatID, "Could not send the file right now. Try again.", nil, SendOpts{ReplyTo: m.ID})
		return
	}
	go a.autoDeleteFile(m.UserID, id, a.C.AutoDeleteTime)
}

// sendBatch: BATCH-<file_id of a json file>. The json is a list of {title,size,caption,file_id,protect}.
func (a *App) sendBatch(m *Msg, fid string) {
	sts, _ := a.T.Send(m.ChatID, "Please wait", nil, SendOpts{})
	a.mu.Lock()
	items, ok := a.batch[fid]
	a.mu.Unlock()
	if !ok {
		var err error
		items, err = a.T.DownloadBatchJSON(fid)
		if err != nil {
			_ = a.T.Edit(m.ChatID, sts, "FAILED", nil)
			a.sendLog("UNABLE TO OPEN FILE: " + err.Error())
			return
		}
		a.mu.Lock()
		a.batch[fid] = items
		a.mu.Unlock()
	}
	for _, it := range items {
		capt := it.Caption
		if a.C.BatchFileCaption != "" {
			capt = script.Named(a.C.BatchFileCaption, map[string]string{
				"file_name": it.Title, "file_size": names.Size(it.Size), "file_caption": it.Caption})
		}
		if capt == "" {
			capt = it.Title
		}
		id, err := a.T.SendCached(m.UserID, it.FileID, capt, nil, SendOpts{Protect: it.Protect})
		if err != nil {
			a.logf("batch send failed: %v", err)
			continue
		}
		go a.autoDeleteFile(m.UserID, id, 600)
		time.Sleep(time.Second)
	}
	_ = a.T.Delete(m.ChatID, sts)
}

// sendDStore: DSTORE-<base64 "first_last_chat[_protect]"> copies a message range.
func (a *App) sendDStore(m *Msg, b64 string) {
	sts, _ := a.T.Send(m.ChatID, "Please wait", nil, SendOpts{})
	for len(b64)%4 != 0 {
		b64 += "="
	}
	raw, err := base64.URLEncoding.DecodeString(b64)
	if err != nil {
		_ = a.T.Edit(m.ChatID, sts, "Bad link", nil)
		return
	}
	parts := strings.SplitN(string(raw), "_", 4)
	if len(parts) < 3 {
		_ = a.T.Edit(m.ChatID, sts, "Bad link", nil)
		return
	}
	first, _ := strconv.Atoi(parts[0])
	last, _ := strconv.Atoi(parts[1])
	chat, _ := strconv.ParseInt(parts[2], 10, 64)
	protect := a.C.ProtectContent
	if len(parts) == 4 {
		protect = parts[3] == "/pbatch"
	}
	for cur := first; cur <= last; cur += 200 {
		end := min(cur+199, last)
		msgs, err := a.T.MessagesRange(chat, cur, end)
		if err != nil {
			a.logf("dstore range: %v", err)
			break
		}
		for _, mc := range msgs {
			mm, ok := mc.(interface{ GetID() int })
			if !ok {
				continue
			}
			tm := asMessage(mc)
			if tm == nil {
				continue
			}
			if d := DocOf(tm); d != nil && a.C.BatchFileCaption != "" {
				capt := script.Named(a.C.BatchFileCaption, map[string]string{
					"file_name": d.Name, "file_size": strconv.FormatInt(d.Size, 10), "file_caption": tm.Message})
				if _, err := a.T.SendCached(m.ChatID, tgutilEncode(d), capt, nil, SendOpts{Protect: protect}); err != nil {
					a.logf("dstore send: %v", err)
				}
			} else if err := a.T.Copy(chat, mm.GetID(), m.ChatID, protect); err != nil {
				a.logf("dstore copy: %v", err)
			}
			time.Sleep(time.Second)
		}
	}
	_ = a.T.Delete(m.ChatID, sts)
}
