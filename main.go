// KuttuBot (Go): Telegram auto-filter bot + website + Mini App.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/bot"
	"github.com/GouthamSER/KuttuBot-Go/internal/config"
	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/web"
)

// lazyBot lets the web server start (and answer health checks) before Telegram is connected.
type lazyBot struct{ app atomic.Pointer[bot.App] }

func (l *lazyBot) SendFile(ctx context.Context, user int64, m *db.Media, s db.Settings) (func(), error) {
	if a := l.app.Load(); a != nil {
		return a.SendFile(ctx, user, m, s)
	}
	return nil, web.ErrUserUnreachable
}

func (l *lazyBot) IsSubscribed(ctx context.Context, user int64) bool {
	if a := l.app.Load(); a != nil {
		return a.IsSubscribed(ctx, user)
	}
	return false
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	ctx := context.Background()

	if err := db.Connect(ctx); err != nil {
		log.Fatalf("mongo: %v", err)
	}
	db.EnsureIndexes(ctx)
	db.ClearTokens(ctx) // old website links die with the restart

	lb := &lazyBot{}
	go func() {
		addr := "0.0.0.0:" + config.C.Port
		log.Printf("web server on %s", addr)
		if err := http.ListenAndServe(addr, web.New(lb).Handler()); err != nil {
			log.Fatalf("web: %v", err)
		}
	}()

	// restart every 24h to clear memory (the container platform starts the process again)
	go func() {
		time.Sleep(24 * time.Hour)
		log.Println("24h restart")
		os.Exit(0)
	}()

	if err := bot.Run(ctx, func(app *bot.App) { lb.app.Store(app) }); err != nil {
		log.Fatalf("bot: %v", err)
	}
}
