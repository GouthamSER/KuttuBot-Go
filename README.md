<p align="center">
  <img src="https://user-images.githubusercontent.com/97418751/212598655-d7637a29-cba8-4ed6-92a4-6534d394b0f7.jpg" width="180" alt="KuttuBot Logo">
</p>

<h1 align="center">ᴋᴜᴛᴛᴜ ʙᴏᴛ™</h1>

<h3 align="center">
  🐹 KuttuBot — Powered by Go
  <br>
  A New Chapter of KuttuBot
  <br>
  <a href="https://github.com/GouthamSER/KuttuBot">🐍 Original Python Version</a>
  ·
  <a href="https://github.com/GouthamSER/KuttuBot-Go">🐹 Go Version</a>
</h3>

<p align="center">
  A Telegram Auto-Filter Bot rewritten in Go.
  <br>
  Search files · Discover movies · Browse posters · Manage Telegram groups
</p>

<p align="center">
  <a href="https://github.com/GouthamSER/KuttuBot-Go/stargazers"><img src="https://img.shields.io/github/stars/GouthamSER/KuttuBot-Go?style=flat-square&color=yellow" alt="Stars"></a>
  <a href="https://github.com/GouthamSER/KuttuBot-Go/fork"><img src="https://img.shields.io/github/forks/GouthamSER/KuttuBot-Go?style=flat-square&color=orange" alt="Forks"></a>
  <a href="https://github.com/GouthamSER/KuttuBot-Go"><img src="https://img.shields.io/github/repo-size/GouthamSER/KuttuBot-Go?style=flat-square&color=green" alt="Size"></a>
  <a href="https://github.com/GouthamSER/KuttuBot-Go/blob/main/LICENSE"><img src="https://img.shields.io/badge/License-GPL--2.0-blue?style=flat-square" alt="License"></a>
  <img src="https://img.shields.io/badge/Language-Go-00ADD8?style=flat-square&logo=go" alt="Go">
</p>

<p align="center">
  <a href="https://telegram.dog/im_goutham_josh"><img src="https://img.shields.io/badge/Telegram-Support%20Group-30302f?style=flat&logo=telegram" alt="Support"></a>
  <a href="https://telegram.dog/wudixh15"><img src="https://img.shields.io/badge/Telegram-Updates%20Channel-30302f?style=flat&logo=telegram" alt="Updates"></a>
</p>

---

## 🚀 About KuttuBot-Go

**KuttuBot-Go** is the Go-language port of the original KuttuBot Telegram Auto-Filter Bot.

The project brings the KuttuBot experience into Go, with a focus on a clean architecture, efficient execution, maintainability and deployment flexibility.

It combines Telegram automation, MongoDB storage, movie information, a public website and a Telegram Mini App.

This is a separate Go implementation, not simply a renamed Python repository.

### 🔗 Related Project

| Project | Description |
|---|---|
| 🐍 [KuttuBot](https://github.com/GouthamSER/KuttuBot) | Original Python implementation using Pyrogram |
| 🐹 [KuttuBot-Go](https://github.com/GouthamSER/KuttuBot-Go) | Go implementation using gotd / gotgproto |

---

## ✨ Features

| Feature | Description |
|---|---|
| 🤖 Telegram Auto Filter | Search indexed Telegram files |
| 📂 File Search | Find files using search queries |
| 🎬 Movie Posters | Movie poster and information lookup |
| 🌐 Public Website | Browse movie posters and search |
| 📱 Telegram Mini App | Open the movie browser inside Telegram |
| 🗄️ MongoDB | Persistent database storage |
| 🔗 Existing Database | Reuses the original MongoDB collections |
| 🐹 Go Architecture | Native Go implementation |
| 🐳 Docker | Container-based deployment |
| ☁️ Buildpack | Supports Go buildpack deployment |
| ⚙️ GitHub Actions | Automated dependency compatibility workflow |
| 🔗 Movie Post Maker | `/link name` builds a ready post (poster, audio, rating, cast, story) with Trailer / More Info / **Click Here to Download** buttons |
| 🔎 Fuzzy Spell Check | Typos suggest titles you really have, then IMDb suggestions |
| 📥 Requests | `/request` and a **Request this movie** button on not-found / spell-check, with admin Added / Not available buttons |
| 🗄 DB Stats | `/dbstats` shows size and free space, with an automatic low-space warning |
| 📋 Auto Command Menu | The Telegram `/` menu is set on every start (users, group admins, bot admins) |
| 📊 Live Site Stats | The website shows total files, users and groups |

*Feature availability and Python parity are still being developed. See Known Limitations below.*

---

## 🛠️ Technology Stack

| Technology | Purpose |
|---|---|
| Go | Main programming language |
| gotgproto | Telegram bot framework |
| gotd/td | Telegram MTProto implementation |
| MongoDB | Database |
| HTML / CSS / JavaScript | Website and Mini App |
| Docker | Container deployment |
| GitHub Actions | Automated build workflow |

---

## 📁 Project Structure

```text
KuttuBot-Go/
│
├── .github/
│   └── workflows/          # GitHub Actions workflows
│
├── internal/
│   ├── bot/                 # Telegram handlers (search, start, filters, admin, inline, indexing)
│   ├── config/              # Configuration management
│   ├── db/                  # MongoDB access
│   ├── names/               # Filename parsing
│   ├── poster/              # Poster and movie information
│   ├── script/              # Bot texts
│   ├── state/               # Runtime state and cached settings
│   ├── tgutil/              # File-id codec, HTML <-> Telegram entities
│   └── web/                 # Website, Mini App API, rate limiting
│
├── miniapp/                 # Telegram Mini App frontend
│
├── site/                    # Public website frontend
│
├── scripts/
│   └── pin-td.sh            # Telegram dependency pinning
│
├── Dockerfile               # Docker configuration
├── Procfile                 # Buildpack process configuration
├── heroku.yml               # Heroku container configuration
├── go.mod                   # Go module dependencies
├── go.sum                   # Dependency checksums
├── main.go                  # Application entry point
├── BROADCAST.txt            # Ready-made 'we moved to Go' broadcast text
├── GO_PORT.md               # Go port development notes
├── LICENSE                  # GPL-2.0 license
└── README.md
```

---

## ⚙️ Configuration

KuttuBot-Go uses the same environment-variable configuration approach as the original Python version.

You don't need a separate configuration system when migrating an existing KuttuBot deployment.

### Required Environment Variables

| Variable | Description |
|---|---|
| `API_ID` | Telegram API ID from my.telegram.org |
| `API_HASH` | Telegram API Hash from my.telegram.org |
| `BOT_TOKEN` | Telegram bot token from @BotFather |
| `DATABASE_URI` | MongoDB connection URI |
| `DATABASE_NAME` | MongoDB database name |
| `CHANNELS` | Telegram channels used for indexing |
| `ADMINS` | Bot administrator IDs |
| `LOG_CHANNEL` | Telegram logging channel ID |

### Optional Environment Variables

| Variable | Description |
|---|---|
| `AUTH_CHANNEL` | Force-subscribe channel (bot must be admin there) |
| `TMDB_API_KEY` | TMDB key: poster fallback and full `/imdb` details when IMDb blocks the server |
| `OMDB_API_KEY` | Optional OMDb key (not needed) |
| `IMDB_PROXY` | Proxy URL for IMDb requests |
| `MINIAPP_URL` | Public URL of the website / Mini App |
| `SESSION` | Session name |
| `AUTO_RESTART` | `true` re-runs the bot automatically; default `false` (Go uses little memory) |
| `AUTO_RESTART_HOURS` | Hours between auto restarts when `AUTO_RESTART=true` (default `24`) |
| `DB_QUOTA_MB` | Your MongoDB plan size in MB, used by `/dbstats` (default `512`) |
| `DB_WARN_MB` | Warn admins when free space falls under this many MB (default `80`) |
| `REQUEST_CHANNEL` | Chat id where `/request` posts go (default `LOG_CHANNEL`) |

### Main Commands

| Command | Who | What |
|---|---|---|
| `/link <name>` | Admin | Movie post with poster, audio, rating, cast, story and a download button (`?start=getfile-<name>`) |
| `/request <name>` | Everyone | Ask admins to add a movie |
| `/imdb <name>` | Everyone | IMDb details |
| `/mediainfo` | Everyone | Media info page for a file or link |
| `/dbstats` | Admin | Database size, free space, counts |
| `/logs`, `/restart`, `/broadcast` | Admin | Maintenance |

The full list lives in `internal/bot/commands.go`; a test keeps it in step with the router.

### Environment Setup

Set your environment variables in your hosting provider's dashboard or local environment.

Example:

```env
API_ID=your_api_id
API_HASH=your_api_hash
BOT_TOKEN=your_bot_token

DATABASE_URI=mongodb+srv://username:password@cluster/
DATABASE_NAME=KuttuBot

CHANNELS=-1001234567890
ADMINS=123456789
LOG_CHANNEL=-1001234567890

PORT=8080
```

**Important:**

- Replace all example values with your actual credentials.
- Never publish your bot token or database credentials.
- Check `internal/config/config.go` for the complete configuration and supported defaults.
- Existing Python deployments may reuse their MongoDB database, but back up your data before migrating.

---

## 🐹 First-Time Setup

KuttuBot-Go includes a GitHub Actions workflow that automatically handles Telegram dependency compatibility.

### Automatic Setup

You don't need to manually configure the Telegram dependency version every time.

The GitHub Action:

1. Checks for a compatible `gotd/td` version.
2. Verifies compatibility with `gotgproto`.
3. Runs Go formatting and static checks.
4. Runs available tests.
5. Builds the application.
6. Commits updated `go.mod` and `go.sum` files when successful.

No environment variables or secrets are required for this dependency-pinning workflow.

### Manual Dependency Setup

If you want to pin the Telegram dependency manually:

```bash
bash scripts/pin-td.sh
```

---

## 🚀 Build & Run Locally

### Requirements

- Go toolchain compatible with the project's `go.mod`.
- Internet connection for downloading dependencies.
- MongoDB instance.
- Telegram API credentials.

### Installation

```bash
git clone https://github.com/GouthamSER/KuttuBot-Go

cd KuttuBot-Go
```

Download dependencies:

```bash
go mod tidy
```

Run static analysis:

```bash
go vet ./...
```

Run tests:

```bash
go test ./...
```

Build:

```bash
go build -o KuttuBot-Go .
```

Start the application:

```bash
./KuttuBot-Go
```

Make sure the required environment variables are configured before starting the bot.

---

## 🐳 Docker Deployment

Docker is the recommended deployment method when you need the `mediainfo` functionality.

### Clone Repository

```bash
git clone https://github.com/GouthamSER/KuttuBot-Go

cd KuttuBot-Go
```

### Build Docker Image

```bash
docker build -t kuttubot-go .
```

### Run Container

```bash
docker run -d \
  --name kuttubot-go \
  --restart unless-stopped \
  -p 8080:8080 \
  --env-file .env \
  kuttubot-go
```

Create a `.env` file containing your configuration before running the container.

---

## ☁️ Koyeb Deployment

KuttuBot-Go supports Dockerfile-based deployment on Koyeb.

### Deployment Steps

1. Push your repository to GitHub.
2. Open [Koyeb](https://app.koyeb.com/).
3. Create a new service.
4. Connect your `KuttuBot-Go` repository.
5. Select **Dockerfile** as the builder.
6. Configure the required environment variables.
7. Expose port `8080` (or the port configured using `PORT`).
8. Set the health-check path to `/health`.
9. Deploy your application.

**Recommended:** Use Dockerfile deployment for full runtime compatibility, including `mediainfo`.

---

## 🟣 Heroku Deployment

KuttuBot-Go includes a `heroku.yml` configuration for container deployment.

### Steps

1. Create a Heroku application.
2. Clone or connect your GitHub repository.
3. Switch to the container stack:

```bash
heroku stack:set container -a YOUR_APP_NAME
```

4. Configure your environment variables.
5. Deploy your application using the Heroku container deployment workflow.

The repository includes the required Docker and Heroku configuration files.

---

## ☁️ Buildpack Deployment

KuttuBot-Go also supports Go Buildpack deployment.

### Configuration

- Builder: Buildpack
- Build configuration: `go.mod`
- Required dependency file: `go.sum`
- Binary: `bin/KuttuBot-Go`
- Start process: `Procfile`

Make sure the following directories remain in the repository root:

```text
site/
miniapp/
```

They are served from the application's working directory.

**Buildpack limitation:** Buildpack environments do not include the `mediainfo` binary. Therefore, `/mediainfo` will not work with a standard Buildpack deployment.

Use Dockerfile deployment if you require this functionality.

---

## 🌐 Public Website

KuttuBot-Go includes a public website frontend.

The website provides a browser-based interface for discovering movie information and indexed content.

- Movie poster browsing.
- Search interface.
- Movie information pages.
- Website frontend served from the `site/` directory.
- Integration with the bot backend.

The website uses the existing MongoDB database and shares the project configuration.

---

## 🎬 Telegram Mini App

KuttuBot-Go includes a Telegram Mini App frontend.

It provides an interface for browsing movie information and indexed files directly inside Telegram.

Frontend files are maintained in:

```text
miniapp/
```

The Mini App is served through the Go application.

---

## 🔄 Migration from Python to Go

Already using the original KuttuBot?

Moving to KuttuBot-Go is designed to be straightforward because both implementations share the same environment-variable approach and MongoDB collections.

### What stays the same?

- Telegram API credentials.
- Bot token.
- MongoDB connection.
- Database name.
- Existing MongoDB collections.
- Website frontend.
- Mini App frontend.

### Migration Recommendations

1. Back up your MongoDB database.
2. Configure the Go application's environment variables.
3. Test the Go version separately.
4. Verify file searching and existing database compatibility.
5. Check the known limitations before switching production traffic.

**Note:** Shared database compatibility does not guarantee that every Python feature is available in the Go version yet.

---

## ⚠️ Development Status & Known Limitations

KuttuBot-Go is actively being developed.

The Go implementation is not yet fully feature-equivalent to the original Python version.

Known limitations:

- `/info` currently provides basic information without a profile photo.
- `/mediainfo` requires the `mediainfo` binary (Dockerfile only) and cannot read files stored on another Telegram datacenter.
- `BATCH-` links work only for files on the bot's home datacenter.
- The Telegram session is stored on the instance disk. After a redeploy, users the bot has not seen since the restart may need to message it once before a broadcast reaches them.
- The bot must be a member of the log channel and an admin of the force-subscribe channel.

Join-request auto-approval, service-message handling, and the full `/imdb` fallback chain (IMDb page, IMDb GraphQL, TMDB, IMDb suggestions) are implemented.

Check the latest commits and GitHub Actions before deploying.

See: [GO_PORT.md](./GO_PORT.md)

---

## 🔧 Development

Contributions, testing and bug reports are welcome.

### Run Tests

```bash
go test ./...
```

### Static Analysis

```bash
go vet ./...
```

### Build

```bash
go build -o KuttuBot-Go .
```

If you encounter a problem:

1. Check your Go version.
2. Check dependency compatibility.
3. Verify your environment variables.
4. Review the application logs.
5. Open a GitHub issue with the error details.

---

## 🙏 Credits

- **Goutham Josh** — KuttuBot maintainer, Go port, development and improvements.
- **gotgproto** — Telegram bot framework.
- **gotd/td** — Telegram MTProto implementation.
- **MongoDB** — Database platform.
- **Original KuttuBot contributors** — Python implementation and foundational features.
- Everyone who supports, tests, stars and contributes to the project 💙

---

## 📜 License

This project is licensed under the **GNU General Public License v2.0 (GPL-2.0)**.

See the [LICENSE](./LICENSE) file for details.

---

## 💙 Support & Community

Have questions, found a bug, or want to contribute?

- 🐙 **Go Repository:** [KuttuBot-Go](https://github.com/GouthamSER/KuttuBot-Go)
- 🐍 **Python Repository:** [KuttuBot](https://github.com/GouthamSER/KuttuBot)
- 💬 **Support Group:** [Join Telegram Support](https://telegram.dog/im_goutham_josh)
- 📢 **Updates Channel:** [Join Updates Channel](https://telegram.dog/wudixh15)

---

<p align="center">
  Made with 💙 by <a href="https://github.com/GouthamSER">Goutham Josh</a>
  <br><br>
  🐍 Python started it.
  <br>
  🐹 Go takes it forward.
  <br><br>
  <a href="https://github.com/GouthamSER/KuttuBot-Go">
    ⭐ Star KuttuBot-Go on GitHub
  </a>
</p>
