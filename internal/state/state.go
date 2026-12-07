// Package state holds runtime globals (the old utils.temp) and the cached chat settings.
package state

import (
	"context"
	"sync"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
)

var (
	mu          sync.RWMutex
	bannedUsers = map[int64]bool{}
	bannedChats = map[int64]bool{}
	settings    = map[int64]db.Settings{}

	ME    int64
	UName string
	BName string
)

func SetBanned(users, chats []int64) {
	mu.Lock()
	defer mu.Unlock()
	bannedUsers, bannedChats = map[int64]bool{}, map[int64]bool{}
	for _, u := range users {
		bannedUsers[u] = true
	}
	for _, c := range chats {
		bannedChats[c] = true
	}
}

func IsBannedUser(id int64) bool { mu.RLock(); defer mu.RUnlock(); return bannedUsers[id] }
func IsBannedChat(id int64) bool { mu.RLock(); defer mu.RUnlock(); return bannedChats[id] }
func BanUser(id int64)           { mu.Lock(); bannedUsers[id] = true; mu.Unlock() }
func UnbanUser(id int64)         { mu.Lock(); delete(bannedUsers, id); mu.Unlock() }
func BanChat(id int64)           { mu.Lock(); bannedChats[id] = true; mu.Unlock() }
func UnbanChat(id int64)         { mu.Lock(); delete(bannedChats, id); mu.Unlock() }

// GetSettings = utils.get_settings (cached).
func GetSettings(ctx context.Context, id int64) db.Settings {
	mu.RLock()
	s, ok := settings[id]
	mu.RUnlock()
	if ok {
		return s
	}
	s = db.GetSettings(ctx, id)
	mu.Lock()
	settings[id] = s
	mu.Unlock()
	return s
}

// SaveSetting = utils.save_group_settings. set mutates the copy.
func SaveSetting(ctx context.Context, id int64, set func(*db.Settings)) {
	s := GetSettings(ctx, id)
	set(&s)
	mu.Lock()
	settings[id] = s
	mu.Unlock()
	db.UpdateSettings(ctx, id, s)
}
