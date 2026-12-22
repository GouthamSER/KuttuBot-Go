package bot

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/config"
	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/script"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
	"github.com/GouthamSER/KuttuBot-Go/internal/web"
)

// App is the bot: it owns the TG client and all in-memory state.
type App struct {
	T *TG
	C *config.Config

	mu       sync.Mutex
	buttons  map[string]string   // msg key -> active search text (with language/quality filter)
	fresh    map[string]string   // msg key -> original search text
	reqUser  map[string]int64    // msg key -> user who searched (0 = anyone)
	spell    map[string][]string // "chat:msg" -> spell suggestions
	selFiles map[string][]db.Media
	selected map[string]map[string]bool
	selMeta  map[string]selMeta
	batch    map[string][]batchItem

	indexLock   sync.Mutex
	indexCancel bool
	skip        int
	autoApprove bool
	welcomeDM   bool
	welcomeMsg  map[int64]int
	started     time.Time
	reqLast     map[string]time.Time
	reqQ        map[string]string
}

type selMeta struct {
	Key    string
	Offset int
	Req    int64
}

func New(t *TG) *App {
	return &App{
		T: t, C: config.C,
		buttons: map[string]string{}, fresh: map[string]string{}, reqUser: map[string]int64{},
		spell: map[string][]string{}, selFiles: map[string][]db.Media{}, selected: map[string]map[string]bool{},
		selMeta: map[string]selMeta{}, batch: map[string][]batchItem{}, welcomeMsg: map[int64]int{},
		skip: 2, autoApprove: envOn("AUTO_APPROVE", true), welcomeDM: envOn("WELCOME_DM", false),
		started: time.Now(),
	}
}

func trimMap[V any](m map[string]V, max int) {
	if len(m) <= max {
		return
	}
	n := 0
	for k := range m {
		delete(m, k)
		n++
		if n >= max/5 {
			break
		}
	}
}

func (a *App) ctx() context.Context { return a.T.Ctx }

func (a *App) isAdmin(id int64) bool { return a.C.IsAdmin(id) }

// mention returns an HTML link to a user.
func mention(id int64, name string) string {
	if name == "" {
		name = strconv.FormatInt(id, 10)
	}
	return fmt.Sprintf(`<a href="tg://user?id=%d">%s</a>`, id, escape(name))
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func (a *App) logf(format string, args ...any) { log.Printf(format, args...) }

// sendLog posts to LOG_CHANNEL, ignoring failures.
func (a *App) sendLog(html string) {
	if a.C.LogChannel == 0 {
		return
	}
	if _, err := a.T.Send(a.C.LogChannel, html, nil, SendOpts{}); err != nil {
		a.logf("log channel send failed: %v", err)
	}
}

// Start is called once the Telegram client is ready.
func (a *App) Start(me int64, username, name string) {
	state.ME, state.UName, state.BName = me, username, name
	users, chats := db.GetBanned(a.ctx())
	state.SetBanned(users, chats)
	a.sendLog(script.RestartTxt)
	go a.dbWatch()
	go a.SetCommands()
}

// ── web.Bot implementation (used by the Mini App) ─────────────────────────────
func (a *App) SendFile(ctx context.Context, userID int64, m *db.Media, s db.Settings) (func(), error) {
	id, err := a.sendStored(userID, m, s.FileSecure)
	if err != nil {
		return nil, err
	}
	return func() { go a.autoDeleteFile(userID, id, a.C.AutoDeleteTime) }, nil
}

func (a *App) IsSubscribed(ctx context.Context, userID int64) bool {
	if a.C.AuthChannel == "" {
		return true
	}
	return a.T.IsSubscribed(a.C.AuthChannel, userID)
}

var _ web.Bot = (*App)(nil)
