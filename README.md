# KuttuBot-Go

Go port of KuttuBot (Telegram auto-filter bot + website + Mini App). Same env vars, same MongoDB collections.

## First time
```
go get github.com/celestix/gotgproto@v1.0.0-beta22   # pulls the gotd/td version gotgproto was built for
go mod tidy        # makes go.sum — commit go.mod + go.sum
go vet ./... && go test ./...
```
Buildpack needs `go.sum` committed. Dockerfile runs `go mod tidy` itself.

## Deploy: Dockerfile (Koyeb / Heroku / any)
Koyeb: Builder = Dockerfile. Expose port 8080 (or `PORT`), health check path `/health`.
Heroku: `heroku stack:set container` (uses heroku.yml).

## Deploy: Buildpack (Koyeb / Heroku)
Builder = Buildpack. Go buildpack reads `go.mod`, builds binary `bin/KuttuBot-Go`, `Procfile` starts it.
`site/` and `miniapp/` must stay in repo root (served from working dir).
Buildpack has no `mediainfo` binary, so `/mediainfo` command will not work there. Use Dockerfile for it.

## Env
Same as the Python bot: API_ID, API_HASH, BOT_TOKEN, DATABASE_URI, DATABASE_NAME, CHANNELS, ADMINS, LOG_CHANNEL, ... (see internal/config/config.go).
