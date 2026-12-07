package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gotd/td/telegram/uploader"
	"math/rand"
	"strings"
	"time"

	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/tgutil"
	"github.com/GouthamSER/KuttuBot-Go/internal/web"
)

// Peers resolves a Bot-API style chat id to an MTProto InputPeer (filled by runtime.go).
type Peers interface {
	InputPeer(id int64) (tg.InputPeerClass, error)
}

// TG wraps the raw MTProto client.
type TG struct {
	API   *tg.Client
	Peers Peers
	Ctx   context.Context
}

var (
	ErrNotModified = errors.New("message not modified")
	ErrBlocked     = web.ErrUserUnreachable
)

// ── errors ─────────────────────────────────────────────────────────────────────
func wrapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case tgerr.Is(err, "MESSAGE_NOT_MODIFIED"):
		return ErrNotModified
	case tgerr.Is(err, "USER_IS_BLOCKED", "PEER_ID_INVALID", "INPUT_USER_DEACTIVATED", "USER_DEACTIVATED", "CHAT_WRITE_FORBIDDEN"):
		return fmt.Errorf("%w: %v", ErrBlocked, err)
	}
	return err
}

// retry runs fn, sleeping through one FLOOD_WAIT.
func (t *TG) retry(fn func() error) error {
	err := fn()
	if d, ok := tgerr.AsFloodWait(err); ok {
		time.Sleep(d + time.Second)
		err = fn()
	}
	return wrapErr(err)
}

// ── keyboards / entities ───────────────────────────────────────────────────────
func markup(kb Keyboard) tg.ReplyMarkupClass {
	if len(kb) == 0 {
		return nil
	}
	rows := make([]tg.KeyboardButtonRow, 0, len(kb))
	for _, r := range kb {
		var bs []tg.KeyboardButtonClass
		for _, b := range r {
			switch {
			case b.WebApp != "":
				bs = append(bs, &tg.KeyboardButtonWebView{Text: b.Text, URL: b.WebApp})
			case b.URL != "":
				bs = append(bs, &tg.KeyboardButtonURL{Text: b.Text, URL: b.URL})
			case b.SwitchInline != "" || b.Data == "" && b.URL == "" && b.WebApp == "":
				bs = append(bs, &tg.KeyboardButtonSwitchInline{Text: b.Text, Query: b.SwitchInline, SamePeer: true})
			default:
				bs = append(bs, &tg.KeyboardButtonCallback{Text: b.Text, Data: []byte(b.Data)})
			}
		}
		if len(bs) > 0 {
			rows = append(rows, tg.KeyboardButtonRow{Buttons: bs})
		}
	}
	return &tg.ReplyInlineMarkup{Rows: rows}
}

func entities(es []tgutil.Entity) []tg.MessageEntityClass {
	var out []tg.MessageEntityClass
	for _, e := range es {
		switch e.Kind {
		case "bold":
			out = append(out, &tg.MessageEntityBold{Offset: e.Offset, Length: e.Length})
		case "italic":
			out = append(out, &tg.MessageEntityItalic{Offset: e.Offset, Length: e.Length})
		case "underline":
			out = append(out, &tg.MessageEntityUnderline{Offset: e.Offset, Length: e.Length})
		case "strike":
			out = append(out, &tg.MessageEntityStrike{Offset: e.Offset, Length: e.Length})
		case "code":
			out = append(out, &tg.MessageEntityCode{Offset: e.Offset, Length: e.Length})
		case "pre":
			out = append(out, &tg.MessageEntityPre{Offset: e.Offset, Length: e.Length, Language: e.Lang})
		case "texturl":
			out = append(out, &tg.MessageEntityTextURL{Offset: e.Offset, Length: e.Length, URL: e.URL})
		case "quote":
			out = append(out, &tg.MessageEntityBlockquote{Offset: e.Offset, Length: e.Length})
		case "spoiler":
			out = append(out, &tg.MessageEntitySpoiler{Offset: e.Offset, Length: e.Length})
		}
	}
	return out
}

func replyTo(id int) tg.InputReplyToClass {
	if id <= 0 {
		return nil
	}
	return &tg.InputReplyToMessage{ReplyToMsgID: id}
}

// sentID digs the new message id out of an Updates answer.
func sentID(u tg.UpdatesClass) int {
	switch v := u.(type) {
	case *tg.UpdateShortSentMessage:
		return v.ID
	case *tg.Updates:
		for _, up := range v.Updates {
			switch x := up.(type) {
			case *tg.UpdateMessageID:
				return x.ID
			case *tg.UpdateNewMessage:
				if m, ok := x.Message.(*tg.Message); ok {
					return m.ID
				}
			case *tg.UpdateNewChannelMessage:
				if m, ok := x.Message.(*tg.Message); ok {
					return m.ID
				}
			}
		}
	}
	return 0
}

// SendOpts are the optional bits of a send.
type SendOpts struct {
	ReplyTo   int
	NoPreview bool
	Protect   bool
}

// ── sending ────────────────────────────────────────────────────────────────────
func (t *TG) Send(chat int64, html string, kb Keyboard, o SendOpts) (int, error) {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return 0, wrapErr(err)
	}
	text, ents := tgutil.ParseHTML(html)
	var id int
	err = t.retry(func() error {
		u, e := t.API.MessagesSendMessage(t.Ctx, &tg.MessagesSendMessageRequest{
			Peer: peer, Message: text, RandomID: rand.Int63(), Entities: entities(ents),
			ReplyMarkup: markup(kb), ReplyTo: replyTo(o.ReplyTo), NoWebpage: o.NoPreview, Noforwards: o.Protect,
		})
		id = sentID(u)
		return e
	})
	return id, err
}

func (t *TG) SendPhoto(chat int64, url, html string, kb Keyboard, o SendOpts) (int, error) {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return 0, wrapErr(err)
	}
	if len([]rune(html)) > 1024 {
		html = string([]rune(html)[:1024])
	}
	text, ents := tgutil.ParseHTML(html)
	var id int
	err = t.retry(func() error {
		u, e := t.API.MessagesSendMedia(t.Ctx, &tg.MessagesSendMediaRequest{
			Peer: peer, Media: &tg.InputMediaPhotoExternal{URL: url}, Message: text, RandomID: rand.Int63(),
			Entities: entities(ents), ReplyMarkup: markup(kb), ReplyTo: replyTo(o.ReplyTo), Noforwards: o.Protect,
		})
		id = sentID(u)
		return e
	})
	return id, err
}

func inputDoc(fileID string) (*tg.InputDocument, error) {
	ref, err := tgutil.DecodeFileID(fileID)
	if err != nil {
		return nil, err
	}
	return &tg.InputDocument{ID: ref.ID, AccessHash: ref.AccessHash}, nil
}

// SendCached sends a stored file id (document/video/audio) with a caption.
func (t *TG) SendCached(chat int64, fileID, captionHTML string, kb Keyboard, o SendOpts) (int, error) {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return 0, wrapErr(err)
	}
	doc, err := inputDoc(fileID)
	if err != nil {
		return 0, err
	}
	text, ents := tgutil.ParseHTML(captionHTML)
	var id int
	err = t.retry(func() error {
		u, e := t.API.MessagesSendMedia(t.Ctx, &tg.MessagesSendMediaRequest{
			Peer: peer, Media: &tg.InputMediaDocument{ID: doc}, Message: text, RandomID: rand.Int63(),
			Entities: entities(ents), ReplyMarkup: markup(kb), ReplyTo: replyTo(o.ReplyTo), Noforwards: o.Protect,
		})
		id = sentID(u)
		return e
	})
	return id, err
}

func (t *TG) Edit(chat int64, msgID int, html string, kb Keyboard) error {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return wrapErr(err)
	}
	text, ents := tgutil.ParseHTML(html)
	return t.retry(func() error {
		_, e := t.API.MessagesEditMessage(t.Ctx, &tg.MessagesEditMessageRequest{
			Peer: peer, ID: msgID, Message: text, Entities: entities(ents), ReplyMarkup: markup(kb), NoWebpage: true,
		})
		return e
	})
}

// EditMarkup changes only the buttons (kb == nil removes them).
func (t *TG) EditMarkup(chat int64, msgID int, kb Keyboard) error {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return wrapErr(err)
	}
	m := markup(kb)
	if m == nil {
		m = &tg.ReplyInlineMarkup{}
	}
	return t.retry(func() error {
		_, e := t.API.MessagesEditMessage(t.Ctx, &tg.MessagesEditMessageRequest{Peer: peer, ID: msgID, ReplyMarkup: m})
		return e
	})
}

func (t *TG) Delete(chat int64, ids ...int) error {
	if len(ids) == 0 {
		return nil
	}
	if chat < -1000000000000 {
		peer, err := t.Peers.InputPeer(chat)
		if err != nil {
			return err
		}
		ch, ok := peer.(*tg.InputPeerChannel)
		if !ok {
			return errors.New("not a channel")
		}
		_, err = t.API.ChannelsDeleteMessages(t.Ctx, &tg.ChannelsDeleteMessagesRequest{
			Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash}, ID: ids})
		return err
	}
	_, err := t.API.MessagesDeleteMessages(t.Ctx, &tg.MessagesDeleteMessagesRequest{Revoke: true, ID: ids})
	return err
}

// Copy copies a message to another chat without the "forwarded from" header.
func (t *TG) Copy(from int64, msgID int, to int64, protect bool) error {
	src, err := t.Peers.InputPeer(from)
	if err != nil {
		return err
	}
	dst, err := t.Peers.InputPeer(to)
	if err != nil {
		return err
	}
	return t.retry(func() error {
		_, e := t.API.MessagesForwardMessages(t.Ctx, &tg.MessagesForwardMessagesRequest{
			FromPeer: src, ToPeer: dst, ID: []int{msgID}, RandomID: []int64{rand.Int63()}, DropAuthor: true, Noforwards: protect})
		return e
	})
}

// Answer answers a callback query (toast, alert, or open url).
func (t *TG) Answer(queryID int64, text string, alert bool, url string) {
	req := &tg.MessagesSetBotCallbackAnswerRequest{QueryID: queryID, Alert: alert, Message: text, URL: url}
	_ = t.retry(func() error { _, e := t.API.MessagesSetBotCallbackAnswer(t.Ctx, req); return e })
}

// ── chat info ──────────────────────────────────────────────────────────────────
func channelOf(p tg.InputPeerClass) (*tg.InputChannel, bool) {
	c, ok := p.(*tg.InputPeerChannel)
	if !ok {
		return nil, false
	}
	return &tg.InputChannel{ChannelID: c.ChannelID, AccessHash: c.AccessHash}, true
}

// ChatTitle returns the title (or "" if unknown).
func (t *TG) ChatTitle(chat int64) string {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return ""
	}
	if ch, ok := channelOf(peer); ok {
		r, err := t.API.ChannelsGetChannels(t.Ctx, []tg.InputChannelClass{ch})
		if err != nil {
			return ""
		}
		for _, c := range r.GetChats() {
			if x, ok := c.(*tg.Channel); ok {
				return x.Title
			}
		}
		return ""
	}
	if c, ok := peer.(*tg.InputPeerChat); ok {
		r, err := t.API.MessagesGetChats(t.Ctx, []int64{c.ChatID})
		if err != nil {
			return ""
		}
		for _, x := range r.GetChats() {
			if y, ok := x.(*tg.Chat); ok {
				return y.Title
			}
		}
	}
	return ""
}

func (t *TG) MemberCount(chat int64) int {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return 0
	}
	if ch, ok := channelOf(peer); ok {
		f, err := t.API.ChannelsGetFullChannel(t.Ctx, ch)
		if err != nil {
			return 0
		}
		if x, ok := f.FullChat.(*tg.ChannelFull); ok {
			return x.ParticipantsCount
		}
	}
	return 0
}

// Role of a user in a chat: owner, admin, member, banned, none.
func (t *TG) Role(chat, user int64) string {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return "none"
	}
	up, err := t.Peers.InputPeer(user)
	if err != nil {
		return "none"
	}
	if ch, ok := channelOf(peer); ok {
		r, err := t.API.ChannelsGetParticipant(t.Ctx, &tg.ChannelsGetParticipantRequest{Channel: ch, Participant: up})
		if err != nil {
			return "none"
		}
		switch r.Participant.(type) {
		case *tg.ChannelParticipantCreator:
			return "owner"
		case *tg.ChannelParticipantAdmin:
			return "admin"
		case *tg.ChannelParticipantBanned:
			return "banned"
		case *tg.ChannelParticipantLeft:
			return "none"
		}
		return "member"
	}
	if c, ok := peer.(*tg.InputPeerChat); ok {
		f, err := t.API.MessagesGetFullChat(t.Ctx, c.ChatID)
		if err != nil {
			return "none"
		}
		if full, ok := f.FullChat.(*tg.ChatFull); ok {
			if ps, ok := full.Participants.(*tg.ChatParticipants); ok {
				for _, p := range ps.Participants {
					switch x := p.(type) {
					case *tg.ChatParticipantCreator:
						if x.UserID == user {
							return "owner"
						}
					case *tg.ChatParticipantAdmin:
						if x.UserID == user {
							return "admin"
						}
					case *tg.ChatParticipant:
						if x.UserID == user {
							return "member"
						}
					}
				}
			}
		}
	}
	return "none"
}

func (t *TG) IsAdmin(chat, user int64) bool {
	r := t.Role(chat, user)
	return r == "owner" || r == "admin"
}

// IsSubscribed implements the force-subscribe check against AUTH_CHANNEL.
func (t *TG) IsSubscribed(channel string, user int64) bool {
	var id int64
	if _, err := fmt.Sscan(channel, &id); err != nil {
		return false
	}
	r := t.Role(id, user)
	return r != "none" && r != "banned"
}

func (t *TG) InviteLink(chat int64) (string, error) {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return "", err
	}
	r, err := t.API.MessagesExportChatInvite(t.Ctx, &tg.MessagesExportChatInviteRequest{Peer: peer})
	if err != nil {
		return "", err
	}
	if l, ok := r.(*tg.ChatInviteExported); ok {
		return l.Link, nil
	}
	return "", errors.New("no invite link")
}

func (t *TG) Leave(chat int64) error {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return err
	}
	if ch, ok := channelOf(peer); ok {
		_, err = t.API.ChannelsLeaveChannel(t.Ctx, ch)
		return err
	}
	if c, ok := peer.(*tg.InputPeerChat); ok {
		_, err = t.API.MessagesDeleteChatUser(t.Ctx, &tg.MessagesDeleteChatUserRequest{ChatID: c.ChatID, UserID: &tg.InputUserSelf{}})
		return err
	}
	return nil
}

func (t *TG) ApproveJoin(chat, user int64) error {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return err
	}
	up, err := t.Peers.InputPeer(user)
	if err != nil {
		return err
	}
	u, ok := up.(*tg.InputPeerUser)
	if !ok {
		return errors.New("not a user")
	}
	_, err = t.API.MessagesHideChatJoinRequest(t.Ctx, &tg.MessagesHideChatJoinRequestRequest{
		Approved: true, Peer: peer, UserID: &tg.InputUser{UserID: u.UserID, AccessHash: u.AccessHash}})
	return err
}

// MessageAt fetches one message (for /delete, /broadcast, indexing).
func (t *TG) MessageAt(chat int64, id int) (*tg.Message, error) {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return nil, err
	}
	var res tg.MessagesMessagesClass
	if ch, ok := channelOf(peer); ok {
		res, err = t.API.ChannelsGetMessages(t.Ctx, &tg.ChannelsGetMessagesRequest{Channel: ch, ID: []tg.InputMessageClass{&tg.InputMessageID{ID: id}}})
	} else {
		res, err = t.API.MessagesGetMessages(t.Ctx, []tg.InputMessageClass{&tg.InputMessageID{ID: id}})
	}
	if err != nil {
		return nil, err
	}
	mods, ok := res.AsModified()
	if !ok {
		return nil, errors.New("no messages")
	}
	for _, m := range mods.GetMessages() {
		if x, ok := m.(*tg.Message); ok {
			return x, nil
		}
	}
	return nil, nil // empty / deleted
}

// MessagesRange fetches ids [from, to] (<= 200) in a chat; deleted ones are skipped.
func (t *TG) MessagesRange(chat int64, from, to int) ([]tg.MessageClass, error) {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return nil, err
	}
	var ids []tg.InputMessageClass
	for i := from; i <= to; i++ {
		ids = append(ids, &tg.InputMessageID{ID: i})
	}
	var res tg.MessagesMessagesClass
	err = t.retry(func() error {
		var e error
		if ch, ok := channelOf(peer); ok {
			res, e = t.API.ChannelsGetMessages(t.Ctx, &tg.ChannelsGetMessagesRequest{Channel: ch, ID: ids})
		} else {
			res, e = t.API.MessagesGetMessages(t.Ctx, ids)
		}
		return e
	})
	if err != nil {
		return nil, err
	}
	mods, ok := res.AsModified()
	if !ok {
		return nil, nil
	}
	return mods.GetMessages(), nil
}

// DocOf pulls the document of a message (video / audio / document), or nil.
func DocOf(m *tg.Message) *Doc {
	md, ok := m.Media.(*tg.MessageMediaDocument)
	if !ok {
		return nil
	}
	d, ok := md.Document.(*tg.Document)
	if !ok {
		return nil
	}
	doc := &Doc{Size: d.Size, Mime: d.MimeType, Kind: "document"}
	for _, a := range d.Attributes {
		switch x := a.(type) {
		case *tg.DocumentAttributeFilename:
			doc.Name = x.FileName
		case *tg.DocumentAttributeVideo:
			if !x.RoundMessage {
				doc.Kind = "video"
			}
		case *tg.DocumentAttributeAudio:
			if !x.Voice {
				doc.Kind = "audio"
			}
		case *tg.DocumentAttributeAnimated, *tg.DocumentAttributeSticker:
			return nil
		}
	}
	doc.Ref = tgutil.FileRef{Type: tgutil.FileTypeNum(doc.Kind), DC: d.DCID, ID: d.ID, AccessHash: d.AccessHash}
	return doc
}

// MediaOf converts a Doc + caption into the Mongo record.
func MediaOf(d *Doc, captionHTML string) db.Media {
	name := strings.NewReplacer("_", " ", "-", " ", ".", " ", "+", " ")
	full := names.RecoverFullName(d.Name, captionHTML)
	return db.Media{
		FileID: tgutil.EncodeFileID(d.Ref), FileName: name.Replace(full), FileSize: d.Size,
		FileType: d.Kind, MimeType: d.Mime, Caption: captionHTML,
	}
}

// ── message conversion helpers ────────────────────────────────────────────────
func fromEntities(es []tg.MessageEntityClass) []tgutil.Entity {
	var out []tgutil.Entity
	for _, e := range es {
		switch x := e.(type) {
		case *tg.MessageEntityBold:
			out = append(out, tgutil.Entity{Kind: "bold", Offset: x.Offset, Length: x.Length})
		case *tg.MessageEntityItalic:
			out = append(out, tgutil.Entity{Kind: "italic", Offset: x.Offset, Length: x.Length})
		case *tg.MessageEntityUnderline:
			out = append(out, tgutil.Entity{Kind: "underline", Offset: x.Offset, Length: x.Length})
		case *tg.MessageEntityStrike:
			out = append(out, tgutil.Entity{Kind: "strike", Offset: x.Offset, Length: x.Length})
		case *tg.MessageEntityCode:
			out = append(out, tgutil.Entity{Kind: "code", Offset: x.Offset, Length: x.Length})
		case *tg.MessageEntityPre:
			out = append(out, tgutil.Entity{Kind: "pre", Offset: x.Offset, Length: x.Length, Lang: x.Language})
		case *tg.MessageEntityTextURL:
			out = append(out, tgutil.Entity{Kind: "texturl", Offset: x.Offset, Length: x.Length, URL: x.URL})
		case *tg.MessageEntityBlockquote:
			out = append(out, tgutil.Entity{Kind: "quote", Offset: x.Offset, Length: x.Length})
		case *tg.MessageEntitySpoiler:
			out = append(out, tgutil.Entity{Kind: "spoiler", Offset: x.Offset, Length: x.Length})
		}
	}
	return out
}

// HTMLOf renders a message's text/caption (with formatting) as HTML.
func HTMLOf(m *tg.Message) string { return tgutil.ToHTML(m.Message, fromEntities(m.Entities)) }

func asMessage(mc tg.MessageClass) *tg.Message {
	m, _ := mc.(*tg.Message)
	return m
}

func tgutilEncode(d *Doc) string { return tgutil.EncodeFileID(d.Ref) }

// Buttons reads the inline keyboard of a message.
func ButtonsOf(m *tg.Message) Keyboard {
	rm, ok := m.ReplyMarkup.(*tg.ReplyInlineMarkup)
	if !ok {
		return nil
	}
	var kb Keyboard
	for _, r := range rm.Rows {
		var row []Btn
		for _, b := range r.Buttons {
			switch x := b.(type) {
			case *tg.KeyboardButtonURL:
				row = append(row, Btn{Text: x.Text, URL: x.URL})
			case *tg.KeyboardButtonCallback:
				row = append(row, Btn{Text: x.Text, Data: string(x.Data)})
			}
		}
		if len(row) > 0 {
			kb = append(kb, row)
		}
	}
	return kb
}

// DownloadBatchJSON downloads a small json file (BATCH links) by stored file id.
func (t *TG) DownloadBatchJSON(fileID string) ([]batchItem, error) {
	ref, err := tgutil.DecodeFileID(fileID)
	if err != nil {
		return nil, err
	}
	res, err := t.API.UploadGetFile(t.Ctx, &tg.UploadGetFileRequest{
		Location: &tg.InputDocumentFileLocation{ID: ref.ID, AccessHash: ref.AccessHash},
		Offset:   0, Limit: 1 << 20,
	})
	if err != nil {
		return nil, err
	}
	f, ok := res.(*tg.UploadFile)
	if !ok {
		return nil, errors.New("file moved to another dc")
	}
	var items []batchItem
	if err := json.Unmarshal(f.Bytes, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// RepliedMsg is the message a command replied to.
type RepliedMsg struct {
	HTML    string
	Doc     *Doc
	Buttons Keyboard
	Raw     *tg.Message
}

// Replied fetches the replied-to message (nil if none).
func (t *TG) Replied(chat int64, id int) *RepliedMsg {
	if id == 0 {
		return nil
	}
	m, err := t.MessageAt(chat, id)
	if err != nil || m == nil {
		return nil
	}
	return &RepliedMsg{HTML: HTMLOf(m), Doc: DocOf(m), Buttons: ButtonsOf(m), Raw: m}
}

// SendBytes uploads an in-memory file as a document (for long lists).
func (t *TG) SendBytes(chat int64, name string, data []byte, captionHTML string) error {
	peer, err := t.Peers.InputPeer(chat)
	if err != nil {
		return err
	}
	f, err := uploader.NewUploader(t.API).FromBytes(t.Ctx, name, data)
	if err != nil {
		return err
	}
	text, ents := tgutil.ParseHTML(captionHTML)
	_, err = t.API.MessagesSendMedia(t.Ctx, &tg.MessagesSendMediaRequest{
		Peer: peer, RandomID: rand.Int63(), Message: text, Entities: entities(ents),
		Media: &tg.InputMediaUploadedDocument{File: f, MimeType: "text/plain",
			Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: name}}},
	})
	return err
}

// ResolveUser turns "123" or "@name" into a user id.
func (t *TG) ResolveUser(arg string) (int64, string, error) {
	arg = strings.TrimSpace(arg)
	var id int64
	if _, err := fmt.Sscan(arg, &id); err == nil {
		return id, "", nil
	}
	r, err := t.API.ContactsResolveUsername(t.Ctx, &tg.ContactsResolveUsernameRequest{Username: strings.TrimPrefix(arg, "@")})
	if err != nil {
		return 0, "", err
	}
	for _, u := range r.Users {
		if x, ok := u.(*tg.User); ok {
			return x.ID, x.FirstName, nil
		}
	}
	return 0, "", errors.New("not a user")
}

// DownloadHead returns the first n bytes of the document in message m (for mediainfo).
// The real file_reference from the message is used, Telegram rejects empty references for downloads.
func (t *TG) DownloadHead(m *tg.Message, n int) ([]byte, error) {
	md, ok := m.Media.(*tg.MessageMediaDocument)
	if !ok {
		return nil, errors.New("not a document")
	}
	d, ok := md.Document.(*tg.Document)
	if !ok {
		return nil, errors.New("not a document")
	}
	ctx, cancel := context.WithTimeout(t.Ctx, 45*time.Second)
	defer cancel()
	loc := &tg.InputDocumentFileLocation{ID: d.ID, AccessHash: d.AccessHash, FileReference: d.FileReference}
	var out []byte
	for len(out) < n {
		res, err := t.API.UploadGetFile(ctx, &tg.UploadGetFileRequest{Location: loc, Offset: int64(len(out)), Limit: 1 << 20})
		if err != nil {
			if tgerr.Is(err, "FILE_MIGRATE_1", "FILE_MIGRATE_2", "FILE_MIGRATE_3", "FILE_MIGRATE_4", "FILE_MIGRATE_5") {
				return out, errors.New("file is stored on another Telegram datacenter, cannot read it from here")
			}
			return out, err
		}
		f, ok := res.(*tg.UploadFile)
		if !ok || len(f.Bytes) == 0 {
			break
		}
		out = append(out, f.Bytes...)
	}
	return out, nil
}

// AnswerInline sends inline results.
func (t *TG) AnswerInline(q *InlineQ, results []tg.InputBotInlineResultClass, next string, cache int, switchText, switchParam string) error {
	req := &tg.MessagesSetInlineBotResultsRequest{
		QueryID: q.QueryID, Results: results, CacheTime: cache, Private: true, NextOffset: next,
	}
	if switchText != "" {
		req.SwitchPm = tg.InlineBotSwitchPM{Text: switchText, StartParam: switchParam}
	}
	_, err := t.API.MessagesSetInlineBotResults(t.Ctx, req)
	return err
}
