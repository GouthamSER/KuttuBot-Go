// Package config reads every setting from environment variables (same names as the old info.py).
package config

import (
	"os"
	"regexp"
	"strconv"
	"strings"
)

var idPattern = regexp.MustCompile(`^.\d+$`)

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func isEnabled(v string, def bool) bool {
	switch strings.ToLower(v) {
	case "true", "yes", "1", "enable", "y":
		return true
	case "false", "no", "0", "disable", "n":
		return false
	}
	return def
}

func atoi64(s string, def int64) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return def
	}
	return n
}

func ids(s string) []int64 {
	var out []int64
	for _, f := range strings.Fields(s) {
		if idPattern.MatchString(f) {
			if n, err := strconv.ParseInt(f, 10, 64); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

type Config struct {
	Session  string
	APIID    int
	APIHash  string
	BotToken string
	Port     string

	AutoRestart      bool // AUTO_RESTART=true re-runs the bot every AUTO_RESTART_HOURS (default off)
	AutoRestartHours int
	DBQuotaMB        int64
	DBWarnMB         int64
	RequestChannel   int64
	CacheTime        int
	UseCaptionFilter bool
	Pics             []string

	Admins         []int64
	Channels       []int64
	AuthUsers      []int64
	AuthChannel    string
	AuthGroups     []int64
	DatabaseURI    string
	DatabaseName   string
	CollectionName string

	LogChannel          int64
	SupportChat         string
	PTTIShowOff         bool
	IMDB                bool
	SingleButton        bool
	CustomFileCaption   string
	BatchFileCaption    string
	MiniappURL          string
	AutoDeleteTime      int
	IMDBTemplate        string
	LongIMDBDescription bool
	SpellCheckReply     bool
	MaxListElm          int
	IndexReqChannel     int64
	FileStoreChannel    []int64
	MelcowNewUsers      bool
	ProtectContent      bool
	PublicFileStore     bool
	TMDBKey             string
	OMDBKey             string
	IMDBProxy           string
}

const defaultIMDBTemplate = "🏷 𝖳𝗂𝗍𝗅𝖾: <a href={url}>{title}</a> \n🔮 𝖸𝖾𝖺𝗋: {year} \n⭐️ 𝖱𝖺𝗍𝗂𝗇𝗀𝗌: {rating}/ 10 \n🎭 𝖦𝖾𝗇𝖾𝗋𝗌: {genres} \n\n🎊 𝖯𝗈𝗐𝖾𝗋𝖾𝖽 𝖡𝗒 [Kuttu Bot](https://t.me/im_kuttu_bot)"

// C is the loaded configuration.
var C = Load()

func Load() *Config {
	c := &Config{}
	c.Session = env("SESSION", "Media_search")
	c.APIID = int(atoi64(env("API_ID", ""), 0))
	c.APIHash = env("API_HASH", "")
	c.BotToken = env("BOT_TOKEN", "")
	c.Port = env("PORT", "8080")
	switch strings.ToLower(env("AUTO_RESTART", "false")) {
	case "1", "true", "yes", "on":
		c.AutoRestart = true
	}
	c.AutoRestartHours = int(atoi64(env("AUTO_RESTART_HOURS", "24"), 24))
	if c.AutoRestartHours < 1 {
		c.AutoRestartHours = 24
	}
	c.CacheTime = int(atoi64(env("CACHE_TIME", "300"), 300))
	c.UseCaptionFilter = env("USE_CAPTION_FILTER", "") != ""
	c.Pics = strings.Fields(env("PICS", "https://telegra.ph/file/8619a6f258621134b7576.jpg https://telegra.ph/file/d8daf35960bbb4a7f8558.jpg"))
	c.Admins = ids(env("ADMINS", ""))
	c.Channels = ids(env("CHANNELS", ""))
	c.AuthUsers = ids(env("AUTH_USERS", ""))
	if len(c.AuthUsers) > 0 {
		c.AuthUsers = append(c.AuthUsers, c.Admins...)
	}
	c.AuthChannel = env("AUTH_CHANNEL", "")
	c.AuthGroups = ids(env("AUTH_GROUP", ""))
	c.DatabaseURI = env("DATABASE_URI", "")
	c.DatabaseName = env("DATABASE_NAME", "")
	c.CollectionName = env("COLLECTION_NAME", "files")
	c.LogChannel = atoi64(env("LOG_CHANNEL", ""), 0)
	c.SupportChat = env("SUPPORT_CHAT", "wudixh15")
	c.PTTIShowOff = isEnabled(env("P_TTI_SHOW_OFF", "True"), false)
	c.IMDB = isEnabled(env("IMDB", "False"), true)
	c.SingleButton = isEnabled(env("SINGLE_BUTTON", "True"), false)
	c.CustomFileCaption = env("CUSTOM_FILE_CAPTION", "")
	c.BatchFileCaption = env("BATCH_FILE_CAPTION", "📂 <em>File Name</em>: <code>{file_name}</code>\n\n ♻ <em>File Size</em>:{file_size} \n\n <b><i>Latest Movies -</i> [ELDORADO](https://t.me/wudixh) </b>")
	c.MiniappURL = strings.TrimRight(strings.TrimSpace(env("MINIAPP_URL", "")), "/")
	if c.MiniappURL != "" && !strings.HasSuffix(c.MiniappURL, "/app") {
		c.MiniappURL += "/app"
	}
	c.AutoDeleteTime = int(atoi64(env("AUTO_DELETE_TIME", "600"), 600))
	c.DBQuotaMB = atoi64(env("DB_QUOTA_MB", "512"), 512)
	c.DBWarnMB = atoi64(env("DB_WARN_MB", "80"), 80)
	c.RequestChannel = atoi64(env("REQUEST_CHANNEL", ""), c.LogChannel)
	c.IMDBTemplate = env("IMDB_TEMPLATE", defaultIMDBTemplate)
	c.LongIMDBDescription = isEnabled(env("LONG_IMDB_DESCRIPTION", "False"), false)
	c.SpellCheckReply = isEnabled(env("SPELL_CHECK_REPLY", "True"), true)
	c.MaxListElm = int(atoi64(env("MAX_LIST_ELM", "0"), 0))
	c.IndexReqChannel = atoi64(env("INDEX_REQ_CHANNEL", ""), c.LogChannel)
	c.FileStoreChannel = ids(env("FILE_STORE_CHANNEL", ""))
	c.MelcowNewUsers = isEnabled(env("MELCOW_NEW_USERS", "True"), true)
	c.ProtectContent = isEnabled(env("PROTECT_CONTENT", "False"), false)
	c.PublicFileStore = isEnabled(env("PUBLIC_FILE_STORE", "False"), true)
	c.TMDBKey = env("TMDB_API_KEY", "")
	c.OMDBKey = env("OMDB_API_KEY", "")
	c.IMDBProxy = env("IMDB_PROXY", "")
	return c
}

func (c *Config) IsAdmin(id int64) bool {
	for _, a := range c.Admins {
		if a == id {
			return true
		}
	}
	return false
}

func (c *Config) IsAuthUser(id int64) bool {
	if len(c.AuthUsers) == 0 {
		return true
	}
	for _, a := range c.AuthUsers {
		if a == id {
			return true
		}
	}
	return false
}

// SpellCheck is a tiny accessor kept for symmetry with the other settings.
func (c *Config) SpellCheck() bool { return c.SpellCheckReply }
