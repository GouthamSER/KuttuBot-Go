package bot

import (
	"github.com/gotd/td/tg"
)

// cmdInfo describes one slash command for the Telegram "/" menu.
// Every command handled in router.go must be listed here (commands_test.go checks it).
type cmdInfo struct {
	Name  string
	Desc  string
	Scope cmdScope
}

type cmdScope int

const (
	scopeUser       cmdScope = iota // everyone
	scopeGroupAdmin                 // group admins (and bot admins)
	scopeBotAdmin                   // bot admins only
)

// commandTable is the single source of truth for the menu. Aliases (mi, req, search, ...) are not listed.
var commandTable = []cmdInfo{
	{"start", "Start the bot", scopeUser},
	{"app", "Open the movie mini app", scopeUser},
	{"movies", "Latest movies", scopeUser},
	{"series", "Latest series", scopeUser},
	{"imdb", "Movie / series details from IMDb", scopeUser},
	{"request", "Request a movie or series", scopeUser},
	{"mediainfo", "Media info of a file or link", scopeUser},
	{"id", "Show your or a chat id", scopeUser},
	{"info", "Show user info", scopeUser},
	{"ping", "Check bot speed", scopeUser},
	{"stats", "Bot status", scopeUser},
	{"usage", "Live memory and uptime", scopeUser},

	{"settings", "Group settings", scopeGroupAdmin},
	{"set_template", "Set the IMDb caption template", scopeGroupAdmin},
	{"connect", "Connect a group to PM", scopeGroupAdmin},
	{"disconnect", "Disconnect a group", scopeGroupAdmin},
	{"connections", "List connected groups", scopeGroupAdmin},
	{"filter", "Add a manual filter", scopeGroupAdmin},
	{"filters", "List manual filters", scopeGroupAdmin},
	{"del", "Delete one filter", scopeGroupAdmin},
	{"delall", "Delete all filters", scopeGroupAdmin},

	{"channel", "Indexed channels", scopeBotAdmin},
	{"dbstats", "Database size and free space", scopeBotAdmin},
	{"logs", "Get the bot log file", scopeBotAdmin},
	{"delete", "Delete indexed files by reply", scopeBotAdmin},
	{"deleteall", "Delete all indexed files", scopeBotAdmin},
	{"broadcast", "Broadcast to all users", scopeBotAdmin},
	{"users", "List users", scopeBotAdmin},
	{"chats", "List chats", scopeBotAdmin},
	{"ban", "Ban a user", scopeBotAdmin},
	{"unban", "Unban a user", scopeBotAdmin},
	{"leave", "Leave a chat", scopeBotAdmin},
	{"disable", "Disable a chat", scopeBotAdmin},
	{"enable", "Enable a chat", scopeBotAdmin},
	{"setskip", "Set the index skip number", scopeBotAdmin},
	{"restart", "Restart the bot", scopeBotAdmin},
	{"link", "Make a movie post with download link", scopeBotAdmin},
	{"approve_on", "Auto-approve join requests: on", scopeBotAdmin},
	{"approve_off", "Auto-approve join requests: off", scopeBotAdmin},
	{"approve_status", "Auto-approve status", scopeBotAdmin},
	{"welcome_on", "Welcome DM: on", scopeBotAdmin},
	{"welcome_off", "Welcome DM: off", scopeBotAdmin},
}

func toBotCommands(max cmdScope) []tg.BotCommand {
	var out []tg.BotCommand
	for _, c := range commandTable {
		if c.Scope <= max {
			out = append(out, tg.BotCommand{Command: c.Name, Description: c.Desc})
		}
	}
	return out
}

// SetCommands registers the "/" menu: everyone, group admins, and each bot admin (full list).
// Safe to call on every start; failures are only logged.
func (a *App) SetCommands() {
	set := func(scope tg.BotCommandScopeClass, cmds []tg.BotCommand, what string) {
		_, err := a.T.API.BotsSetBotCommands(a.ctx(), &tg.BotsSetBotCommandsRequest{Scope: scope, LangCode: "", Commands: cmds})
		if err != nil {
			a.logf("set commands (%s) failed: %v", what, err)
		}
	}
	set(&tg.BotCommandScopeDefault{}, toBotCommands(scopeUser), "default")
	set(&tg.BotCommandScopeChatAdmins{}, toBotCommands(scopeGroupAdmin), "group admins")
	all := toBotCommands(scopeBotAdmin)
	for _, id := range a.C.Admins {
		peer, err := a.T.Peers.InputPeer(id)
		if err != nil {
			continue
		}
		set(&tg.BotCommandScopePeer{Peer: peer}, all, "admin")
	}
	a.logf("bot commands menu updated (%d user, %d total)", len(toBotCommands(scopeUser)), len(all))
}
