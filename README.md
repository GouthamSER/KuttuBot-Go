# KuttuBot-Go

Go port of KuttuBot (Telegram auto-filter bot + website + Mini App). Same env vars, same MongoDB collections.

## First time
Nothing to run by hand. The GitHub Action finds a gotd/td version that compiles with gotgproto, runs vet/test/build,
then commits `go.mod` + `go.sum` back to the repo. No env vars or secrets needed for CI.
Manual: `bash scripts/pin-td.sh`.

## Deploy: Dockerfile (Koyeb / Heroku / any)
Koyeb: Builder = Dockerfile. Expose port 8080 (or `PORT`), health check path `/health`.
Heroku: `heroku stack:set container` (uses heroku.yml).

## Deploy: Buildpack (Koyeb / Heroku)
Builder = Buildpack. Needs `go.sum` committed (the Action does it). Go buildpack reads `go.mod`, builds binary `bin/KuttuBot-Go`, `Procfile` starts it.
`site/` and `miniapp/` must stay in repo root (served from working dir).
Buildpack has no `mediainfo` binary, so `/mediainfo` command will not work there. Use Dockerfile for it.

## Env
Same as the Python bot: API_ID, API_HASH, BOT_TOKEN, DATABASE_URI, DATABASE_NAME, CHANNELS, ADMINS, LOG_CHANNEL, ... (see internal/config/config.go).
