// Package bot is the Telegram side: a thin MTProto wrapper (tg.go), the gotgproto glue (runtime.go)
// and the handlers (everything else). Handlers only see the small types below, so a change in the
// gotgproto API only needs fixes in runtime.go.
package bot

import (
	"github.com/GouthamSER/KuttuBot-Go/internal/tgutil"
)

type ChatKind int

const (
	KindPrivate ChatKind = iota
	KindGroup
	KindChannel
)

// Doc is a document/video/audio attached to a message.
type Doc struct {
	Ref  tgutil.FileRef
	Name string
	Size int64
	Mime string
	Kind string // "video" | "audio" | "document"
}

// Msg is one incoming message.
type Msg struct {
	ID        int
	ChatID    int64 // Bot-API style: users +id, groups -id, channels -100id
	Kind      ChatKind
	ChatTitle string
	UserID    int64 // 0 for anonymous / channel posts
	UserName  string
	Username  string
	Text      string
	Caption   string // caption as HTML
	ReplyToID int
	Doc       *Doc
	HasMedia  bool
	FwdChatID int64
	FwdMsgID  int
	FwdUser   string
	Service   *ServiceMsg
	Outgoing  bool
}

// ServiceMsg covers "bot added to group" / "member joined".
type ServiceMsg struct {
	NewMembers []int64
	AddedBy    int64
}

// Cb is a callback-button press.
type Cb struct {
	QueryID   int64
	Data      string
	UserID    int64
	UserName  string
	ChatID    int64
	Kind      ChatKind
	ChatTitle string
	MsgID     int
}

// InlineQ is an inline query.
type InlineQ struct {
	QueryID int64
	UserID  int64
	Query   string
	Offset  string
}

// JoinReq is a chat join request.
type JoinReq struct {
	ChatID    int64
	ChatTitle string
	UserID    int64
	UserName  string
}

// Btn is one inline button.
type Btn struct {
	Text, Data, URL, WebApp, SwitchInline string
}

type Keyboard [][]Btn

func CB(text, data string) Btn { return Btn{Text: text, Data: data} }
func URL(text, url string) Btn { return Btn{Text: text, URL: url} }
func Row(b ...Btn) []Btn       { return b }
