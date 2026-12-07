# KuttuBot — Go port

Same Mongo collections, same `site/` and `miniapp/` files, same env vars. Telegram runs on gotgproto (gotd, MTProto).

## Build
    go mod tidy        # downloads gotgproto, gotd, mongo-driver, sqlite (needs internet)
    go vet ./...
    go test ./...      # names parser, file-id codec, html<->entities
    go build -o kuttubot .
    ./kuttubot

Docker: `Dockerfile` (rename to `Dockerfile` for Koyeb). Env vars are unchanged (API_ID, API_HASH, BOT_TOKEN, DATABASE_URI, ...).

## Status
Written without a compiler for the Telegram packages (dependency downloads were blocked while writing).
`internal/names`, `internal/tgutil`, `internal/poster`, `internal/config` compile and `names`/`tgutil` tests pass.
Expect a few compile errors in `internal/bot` on the first `go build`; the gotgproto-specific code is only in
`internal/bot/runtime.go`, the raw MTProto calls only in `internal/bot/tg.go`.

## Known gaps vs the Python bot
- Join-request auto-approve and "bot added to group / member joined" service messages are implemented (`OnJoinRequest`, `onService`) but not yet wired in `runtime.go` (needs the right gotgproto handler for raw updates).
- `/info` shows basic info only (no profile photo).
- `/mediainfo` needs the `mediainfo` binary (in Dockerfile).
- `BATCH-` links only work when the json file is on the bot's home DC.
- Old filters that stored a media file keep working (full Pyrogram file ids are decoded).
