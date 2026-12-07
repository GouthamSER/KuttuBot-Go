package db

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/GouthamSER/KuttuBot-Go/internal/config"
)

// Settings is the per-chat settings document (same keys as before).
type Settings struct {
	Button     bool   `bson:"button"`
	BotPM      bool   `bson:"botpm"`
	FileSecure bool   `bson:"file_secure"`
	IMDB       bool   `bson:"imdb"`
	SpellCheck bool   `bson:"spell_check"`
	Welcome    bool   `bson:"welcome"`
	Template   string `bson:"template"`
}

func DefaultSettings() Settings {
	c := config.C
	return Settings{c.SingleButton, c.PTTIShowOff, c.ProtectContent, c.IMDB, c.SpellCheckReply, c.MelcowNewUsers, c.IMDBTemplate}
}

type BanStatus struct {
	IsBanned  bool   `bson:"is_banned"`
	BanReason string `bson:"ban_reason"`
}

type User struct {
	ID        int64     `bson:"id"`
	Name      string    `bson:"name"`
	BanStatus BanStatus `bson:"ban_status"`
}

type ChatStatus struct {
	IsDisabled bool   `bson:"is_disabled"`
	Reason     string `bson:"reason"`
}

type Chat struct {
	ID         int64      `bson:"id"`
	Title      string     `bson:"title"`
	ChatStatus ChatStatus `bson:"chat_status"`
	Settings   *Settings  `bson:"settings,omitempty"`
}

func AddUser(ctx context.Context, id int64, name string) {
	_, _ = Users.InsertOne(ctx, User{ID: id, Name: name})
}

func IsUserExist(ctx context.Context, id int64) bool {
	return Users.FindOne(ctx, bson.M{"id": id}).Err() == nil
}

func TotalUsers(ctx context.Context) int64 {
	n, _ := Users.CountDocuments(ctx, bson.M{})
	return n
}

func RemoveBan(ctx context.Context, id int64) {
	_, _ = Users.UpdateOne(ctx, bson.M{"id": id}, bson.M{"$set": bson.M{"ban_status": BanStatus{}}})
}

func BanUser(ctx context.Context, id int64, reason string) {
	if reason == "" {
		reason = "No Reason"
	}
	_, _ = Users.UpdateOne(ctx, bson.M{"id": id}, bson.M{"$set": bson.M{"ban_status": BanStatus{true, reason}}})
}

func GetBanStatus(ctx context.Context, id int64) BanStatus {
	var u User
	if err := Users.FindOne(ctx, bson.M{"id": id}).Decode(&u); err != nil {
		return BanStatus{}
	}
	return u.BanStatus
}

func AllUsers(ctx context.Context) ([]User, error) {
	cur, err := Users.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var out []User
	return out, cur.All(ctx, &out)
}

func DeleteUser(ctx context.Context, id int64) {
	_, _ = Users.DeleteMany(ctx, bson.M{"id": id})
}

func GetBanned(ctx context.Context) (users, chats []int64) {
	if cur, err := Users.Find(ctx, bson.M{"ban_status.is_banned": true}); err == nil {
		var us []User
		_ = cur.All(ctx, &us)
		for _, u := range us {
			users = append(users, u.ID)
		}
	}
	if cur, err := Groups.Find(ctx, bson.M{"chat_status.is_disabled": true}); err == nil {
		var cs []Chat
		_ = cur.All(ctx, &cs)
		for _, c := range cs {
			chats = append(chats, c.ID)
		}
	}
	return
}

func AddChat(ctx context.Context, id int64, title string) {
	_, _ = Groups.InsertOne(ctx, Chat{ID: id, Title: title})
}

// GetChat returns nil when the chat is unknown.
func GetChat(ctx context.Context, id int64) *ChatStatus {
	var c Chat
	if err := Groups.FindOne(ctx, bson.M{"id": id}).Decode(&c); err != nil {
		return nil
	}
	return &c.ChatStatus
}

func ReEnableChat(ctx context.Context, id int64) {
	_, _ = Groups.UpdateOne(ctx, bson.M{"id": id}, bson.M{"$set": bson.M{"chat_status": ChatStatus{}}})
}

func DisableChat(ctx context.Context, id int64, reason string) {
	if reason == "" {
		reason = "No Reason"
	}
	_, _ = Groups.UpdateOne(ctx, bson.M{"id": id}, bson.M{"$set": bson.M{"chat_status": ChatStatus{true, reason}}})
}

func TotalChats(ctx context.Context) int64 {
	n, _ := Groups.CountDocuments(ctx, bson.M{})
	return n
}

func AllChats(ctx context.Context) ([]Chat, error) {
	cur, err := Groups.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var out []Chat
	return out, cur.All(ctx, &out)
}

func DBSize(ctx context.Context) int64 {
	var r bson.M
	if err := DB.RunCommand(ctx, bson.D{{Key: "dbstats", Value: 1}}).Decode(&r); err != nil {
		return 0
	}
	switch v := r["dataSize"].(type) {
	case int32:
		return int64(v)
	case int64:
		return v
	case float64:
		return int64(v)
	}
	return 0
}

// ── chat settings with cache (utils.get_settings / save_group_settings) ───────
func GetSettings(ctx context.Context, id int64) Settings {
	var c Chat
	if err := Groups.FindOne(ctx, bson.M{"id": id}).Decode(&c); err == nil && c.Settings != nil {
		return *c.Settings
	}
	return DefaultSettings()
}

func UpdateSettings(ctx context.Context, id int64, s Settings) {
	_, _ = Groups.UpdateOne(ctx, bson.M{"id": id}, bson.M{"$set": bson.M{"settings": s}}, options.Update())
}
