package bot

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/celestix/gotgproto"
	"github.com/celestix/gotgproto/dispatcher/handlers"
	"github.com/celestix/gotgproto/dispatcher/handlers/filters"
	"github.com/celestix/gotgproto/ext"
	"github.com/celestix/gotgproto/sessionMaker"
	"github.com/celestix/gotgproto/storage"
	"github.com/glebarez/sqlite"
	"github.com/gotd/td/tg"

	"github.com/GouthamSER/KuttuBot-Go/internal/config"
)

// This file is the ONLY place that touches gotgproto's dispatcher API.
// If a gotgproto release renames something, fix it here.

// peerStore resolves Bot-API style chat ids to InputPeers. Channels the bot has never "seen" are not in
// gotgproto's storage, so their access hash is fetched once with channels.getChannels and cached.
type peerStore struct {
	ps    *storage.PeerStorage
	api   *tg.Client
	ctx   context.Context
	mu    sync.Mutex
	cache map[int64]tg.InputPeerClass
}

func (p *peerStore) InputPeer(id int64) (tg.InputPeerClass, error) {
	if id <= -1000000000000 {
		raw := -id - 1000000000000
		if ip := p.ps.GetInputPeerById(raw); ip != nil {
			if _, empty := ip.(*tg.InputPeerEmpty); !empty {
				return ip, nil
			}
		}
		p.mu.Lock()
		if ip, ok := p.cache[id]; ok {
			p.mu.Unlock()
			return ip, nil
		}
		p.mu.Unlock()
		var hash int64
		res, err := p.api.ChannelsGetChannels(p.ctx, []tg.InputChannelClass{&tg.InputChannel{ChannelID: raw}})
		if err == nil {
			if cs, ok := res.(interface{ GetChats() []tg.ChatClass }); ok {
				for _, c := range cs.GetChats() {
					if ch, ok := c.(*tg.Channel); ok && ch.ID == raw {
						hash = ch.AccessHash
					}
				}
			}
		}
		if err != nil && hash == 0 {
			return nil, fmt.Errorf("PEER_ID_INVALID: cannot resolve channel %d: %v", id, err)
		}
		ip := &tg.InputPeerChannel{ChannelID: raw, AccessHash: hash}
		p.mu.Lock()
		p.cache[id] = ip
		p.mu.Unlock()
		return ip, nil
	}
	if id < 0 { // basic group
		return &tg.InputPeerChat{ChatID: -id}, nil
	}
	ip := p.ps.GetInputPeerById(id)
	if ip == nil {
		// never seen in this session: try without a hash (works for users who already talked to the bot)
		return &tg.InputPeerUser{UserID: id}, nil
	}
	if _, empty := ip.(*tg.InputPeerEmpty); empty {
		return &tg.InputPeerUser{UserID: id}, nil
	}
	return ip, nil
}

func replyID(m *tg.Message) int {
	if h, ok := m.ReplyTo.(*tg.MessageReplyHeader); ok {
		return h.ReplyToMsgID
	}
	return 0
}

func (r *tgRuntime) toMsg(u *ext.Update) *Msg {
	em := u.EffectiveMessage
	if em == nil || em.Message == nil {
		return nil
	}
	raw := em.Message
	m := &Msg{ID: raw.ID, Text: raw.Message, ReplyToID: replyID(raw), Outgoing: raw.Out, HasMedia: raw.Media != nil}
	if usr := u.EffectiveUser(); usr != nil {
		m.UserID, m.UserName, m.Username = usr.ID, usr.FirstName, usr.Username
	}
	switch p := raw.PeerID.(type) {
	case *tg.PeerUser:
		m.Kind, m.ChatID = KindPrivate, m.UserID
	case *tg.PeerChat:
		m.Kind, m.ChatID = KindGroup, -p.ChatID
		if c, ok := u.Entities.Chats[p.ChatID]; ok {
			m.ChatTitle = c.Title
		}
	case *tg.PeerChannel:
		m.ChatID = -1000000000000 - p.ChannelID
		m.Kind = KindGroup
		if c, ok := u.Entities.Channels[p.ChannelID]; ok {
			m.ChatTitle = c.Title
			if c.Broadcast {
				m.Kind = KindChannel
			}
		}
	}
	if m.Kind != KindPrivate {
		if f, ok := raw.FromID.(*tg.PeerUser); ok {
			m.UserID = f.UserID
		} else {
			m.UserID = 0
		}
	}
	if em.IsService {
		sv := &ServiceMsg{}
		switch a := em.Action.(type) {
		case *tg.MessageActionChatAddUser:
			sv.NewMembers, sv.AddedBy = a.Users, m.UserID
		case *tg.MessageActionChatCreate:
			sv.NewMembers, sv.AddedBy = a.Users, m.UserID
		case *tg.MessageActionChatJoinedByLink, *tg.MessageActionChatJoinedByRequest:
			if m.UserID != 0 {
				sv.NewMembers = []int64{m.UserID}
			}
		}
		m.Service = sv
	}
	if d := DocOf(raw); d != nil {
		m.Doc = d
		m.Caption = HTMLOf(raw)
		m.Text = ""
	}
	if raw.FwdFrom.FromID != nil {
		if ch, ok := raw.FwdFrom.FromID.(*tg.PeerChannel); ok {
			m.FwdChatID, m.FwdMsgID = -1000000000000-ch.ChannelID, raw.FwdFrom.ChannelPost
		}
	}
	return m
}

type tgRuntime struct {
	app *App
}

// Run connects to Telegram, wires the handlers and blocks until the client stops.
func Run(ctx context.Context, onReady func(*App)) error {
	c := config.C
	if c.APIID == 0 || c.APIHash == "" || c.BotToken == "" {
		return errors.New("API_ID, API_HASH and BOT_TOKEN must be set")
	}
	client, err := gotgproto.NewClient(c.APIID, c.APIHash, gotgproto.ClientTypeBot(c.BotToken),
		&gotgproto.ClientOpts{
			Session:          sessionMaker.SqlSession(sqlite.Open(c.Session + ".session")),
			DisableCopyright: true,
		})
	if err != nil {
		return err
	}
	t := &TG{API: client.API(), Peers: &peerStore{ps: client.PeerStorage, api: client.API(), ctx: ctx, cache: map[int64]tg.InputPeerClass{}}, Ctx: ctx}
	app := New(t)
	rt := &tgRuntime{app: app}

	d := client.Dispatcher
	d.AddHandler(handlers.NewMessage(filters.Message.All, func(_ *ext.Context, u *ext.Update) error {
		// edits (a reaction on a group message arrives as an "edit" update) are not new messages
		switch u.UpdateClass.(type) {
		case *tg.UpdateEditMessage, *tg.UpdateEditChannelMessage, *tg.UpdateNewScheduledMessage:
			return nil
		}
		if m := rt.toMsg(u); m != nil {
			go app.OnMessage(m)
		}
		return nil
	}))
	d.AddHandler(handlers.NewCallbackQuery(filters.CallbackQuery.All, func(_ *ext.Context, u *ext.Update) error {
		q := u.CallbackQuery
		if q == nil {
			return nil
		}
		cb := &Cb{QueryID: q.QueryID, Data: string(q.Data), UserID: q.UserID, MsgID: q.MsgID}
		if usr, ok := u.Entities.Users[q.UserID]; ok {
			cb.UserName = usr.FirstName
		}
		switch p := q.Peer.(type) {
		case *tg.PeerUser:
			cb.Kind, cb.ChatID = KindPrivate, p.UserID
		case *tg.PeerChat:
			cb.Kind, cb.ChatID = KindGroup, -p.ChatID
			if ch, ok := u.Entities.Chats[p.ChatID]; ok {
				cb.ChatTitle = ch.Title
			}
		case *tg.PeerChannel:
			cb.Kind, cb.ChatID = KindGroup, -1000000000000-p.ChannelID
			if ch, ok := u.Entities.Channels[p.ChannelID]; ok {
				cb.ChatTitle = ch.Title
			}
		}
		go app.OnCallback(cb)
		return nil
	}))
	d.AddHandler(handlers.NewInlineQuery(filters.InlineQuery.All, func(_ *ext.Context, u *ext.Update) error {
		q := u.InlineQuery
		if q == nil {
			return nil
		}
		go app.OnInline(&InlineQ{QueryID: q.QueryID, UserID: q.UserID, Query: q.Query, Offset: q.Offset})
		return nil
	}))

	// join requests (bots get UpdateBotChatInviteRequester)
	d.AddHandler(handlers.NewAnyUpdate(func(_ *ext.Context, u *ext.Update) error {
		r, ok := u.UpdateClass.(*tg.UpdateBotChatInviteRequester)
		if !ok {
			return nil
		}
		j := &JoinReq{UserID: r.UserID}
		switch p := r.Peer.(type) {
		case *tg.PeerChat:
			j.ChatID = -p.ChatID
			if ch, ok := u.Entities.Chats[p.ChatID]; ok {
				j.ChatTitle = ch.Title
			}
		case *tg.PeerChannel:
			j.ChatID = -1000000000000 - p.ChannelID
			if ch, ok := u.Entities.Channels[p.ChannelID]; ok {
				j.ChatTitle = ch.Title
			}
		default:
			return nil
		}
		if usr, ok := u.Entities.Users[r.UserID]; ok {
			j.UserName = usr.FirstName
		}
		go app.OnJoinRequest(j)
		return nil
	}))

	me := client.Self
	onReady(app)
	app.Start(me.ID, me.Username, me.FirstName)
	return client.Idle()
}
