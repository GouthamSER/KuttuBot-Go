package bot

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gotd/td/tg"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
)

var indexLink = regexp.MustCompile(`(https://)?(t\.me/|telegram\.me/|telegram\.dog/)(c/)?(\d+|[a-zA-Z_0-9]+)/(\d+)$`)

// sendForIndex: a forwarded channel post or a t.me link starts an index request.
func (a *App) sendForIndex(m *Msg) {
	var chat int64
	var last int
	switch {
	case m.Text != "" && indexLink.MatchString(m.Text):
		g := indexLink.FindStringSubmatch(m.Text)
		last, _ = strconv.Atoi(g[5])
		if n, err := strconv.ParseInt(g[4], 10, 64); err == nil {
			chat = -1000000000000 - n
		} else {
			a.reply(m, "Usernames in links are not supported here, forward a message from the channel instead.")
			return
		}
	case m.FwdChatID != 0:
		chat, last = m.FwdChatID, m.FwdMsgID
	default:
		return
	}
	if _, err := a.T.MessageAt(chat, last); err != nil {
		a.reply(m, "Make Sure That Iam An Admin In The Channel, if channel is private")
		return
	}
	if a.isAdmin(m.UserID) {
		_, _ = a.T.Send(m.ChatID, fmt.Sprintf("Do you Want To Index This Channel/ Group ?\n\nChat ID/ Username: <code>%d</code>\nLast Message ID: <code>%d</code>", chat, last),
			Keyboard{Row(CB("Yes", fmt.Sprintf("index#accept#%d#%d#%d", chat, last, m.UserID))), Row(CB("close", "close_data"))}, SendOpts{ReplyTo: m.ID})
		return
	}
	link, err := a.T.InviteLink(chat)
	if err != nil {
		a.reply(m, "Make sure iam an admin in the chat and have permission to invite users.")
		return
	}
	_, _ = a.T.Send(a.C.IndexReqChannel, fmt.Sprintf("#IndexRequest\n\nBy : %s (<code>%d</code>)\nChat ID/ Username - <code> %d</code>\nLast Message ID - <code>%d</code>\nInviteLink - %s",
		mention(m.UserID, m.UserName), m.UserID, chat, last, link),
		Keyboard{Row(CB("Accept Index", fmt.Sprintf("index#accept#%d#%d#%d", chat, last, m.UserID))),
			Row(CB("Reject Index", fmt.Sprintf("index#reject#%d#%d#%d", chat, m.ID, m.UserID)))}, SendOpts{})
	a.reply(m, "ThankYou For the Contribution, Wait For My Moderators to verify the files.")
}

func (a *App) cbIndex(c *Cb) {
	if strings.HasPrefix(c.Data, "index_cancel") {
		a.mu.Lock()
		a.indexCancel = true
		a.mu.Unlock()
		a.T.Answer(c.QueryID, "Cancelling Indexing", false, "")
		return
	}
	p := strings.Split(c.Data, "#")
	if len(p) != 5 {
		return
	}
	var chat, from int64
	var last int
	scanInt(p[2], &chat)
	scanInt(p[3], &last)
	scanInt(p[4], &from)
	if p[1] == "reject" {
		_ = a.T.Delete(c.ChatID, c.MsgID)
		_, _ = a.T.Send(from, fmt.Sprintf("Your Submission for indexing %d has been decliened by our moderators.", chat), nil, SendOpts{ReplyTo: last})
		return
	}
	if !a.indexLock.TryLock() {
		a.T.Answer(c.QueryID, "Wait until previous process complete.", true, "")
		return
	}
	a.T.Answer(c.QueryID, "Processing...⏳", true, "")
	if !a.isAdmin(from) {
		_, _ = a.T.Send(from, fmt.Sprintf("Your Submission for indexing %d has been accepted by our moderators and will be added soon.", chat), nil, SendOpts{ReplyTo: last})
	}
	_ = a.T.Edit(c.ChatID, c.MsgID, "Starting Indexing", Keyboard{Row(CB("Cancel", "index_cancel"))})
	go func() {
		defer a.indexLock.Unlock()
		a.indexFiles(c, chat, last)
	}()
}

// indexFiles walks messages [skip .. last] of a chat and stores every video/audio/document.
func (a *App) indexFiles(c *Cb, chat int64, last int) {
	var total, dup, errs, deleted, noMedia, unsupported, current int
	a.mu.Lock()
	a.indexCancel = false
	current = a.skip
	a.mu.Unlock()
	summary := func(head string) string {
		return fmt.Sprintf("%s\n\nSaved <code>%d</code> files to dataBase!\nDuplicate Files Skipped: <code>%d</code>\nDeleted Messages Skipped: <code>%d</code>\nNon-Media messages skipped: <code>%d</code>\nUnsupported Media: <code>%d</code>\nErrors Occurred: <code>%d</code>",
			head, total, dup, deleted, noMedia+unsupported, unsupported, errs)
	}
	for cur := current; cur <= last; cur += 200 {
		end := min(cur+199, last)
		msgs, err := a.T.MessagesRange(chat, max(cur, 1), end)
		if err != nil {
			_ = a.T.Edit(c.ChatID, c.MsgID, "Error: "+escape(err.Error()), nil)
			return
		}
		got := map[int]bool{}
		for _, mc := range msgs {
			a.mu.Lock()
			cancel := a.indexCancel
			a.mu.Unlock()
			if cancel {
				_ = a.T.Edit(c.ChatID, c.MsgID, summary("Successfully Cancelled!!"), nil)
				return
			}
			switch x := mc.(type) {
			case *tg.Message:
				got[x.ID] = true
				if x.Media == nil {
					noMedia++
					continue
				}
				d := DocOf(x)
				if d == nil {
					unsupported++
					continue
				}
				ok, code := db.SaveFile(a.ctx(), MediaOf(d, HTMLOf(x)))
				switch {
				case ok:
					total++
				case code == 0:
					dup++
				default:
					errs++
				}
			}
		}
		deleted += (end - max(cur, 1) + 1) - len(got)
		current = end
		_ = a.T.Edit(c.ChatID, c.MsgID, fmt.Sprintf("Total messages fetched: <code>%d</code>\nTotal messages saved: <code>%d</code>\nDuplicate Files Skipped: <code>%d</code>\nDeleted Messages Skipped: <code>%d</code>\nNon-Media messages skipped: <code>%d</code>\nUnsupported Media: <code>%d</code>\nErrors Occurred: <code>%d</code>",
			current, total, dup, deleted, noMedia, unsupported, errs), Keyboard{Row(CB("Cancel", "index_cancel"))})
	}
	_ = a.T.Edit(c.ChatID, c.MsgID, summary("Succesfully saved to dataBase!"), nil)
	_ = state.ME
}
