// Package db talks to MongoDB using the SAME collections the Python bot used:
// users, groups, files (COLLECTION_NAME), web_tokens, CONNECTION and one collection per group for filters.
package db

import (
	"context"
	"regexp"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/GouthamSER/KuttuBot-Go/internal/config"
)

var (
	Client *mongo.Client
	DB     *mongo.Database
	Users  *mongo.Collection
	Groups *mongo.Collection
	Files  *mongo.Collection
	Tokens *mongo.Collection
	Conns  *mongo.Collection
)

func Connect(ctx context.Context) error {
	c, err := mongo.Connect(ctx, options.Client().ApplyURI(config.C.DatabaseURI))
	if err != nil {
		return err
	}
	if err := c.Ping(ctx, nil); err != nil {
		return err
	}
	Client = c
	DB = c.Database(config.C.DatabaseName)
	Users = DB.Collection("users")
	Groups = DB.Collection("groups")
	Files = DB.Collection(config.C.CollectionName)
	Tokens = DB.Collection("web_tokens")
	Conns = DB.Collection("CONNECTION")
	return nil
}

// ── Media ──────────────────────────────────────────────────────────────────────
type Media struct {
	FileID   string `bson:"_id" json:"file_id"`
	FileRef  string `bson:"file_ref,omitempty"`
	FileName string `bson:"file_name"`
	FileSize int64  `bson:"file_size"`
	FileType string `bson:"file_type,omitempty"`
	MimeType string `bson:"mime_type,omitempty"`
	Caption  string `bson:"caption,omitempty"`
}

func EnsureIndexes(ctx context.Context) {
	_ = DB.Collection("file_meta").Drop(ctx) // old cache collection from an earlier build: not used any more
	_, _ = Files.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "file_name", Value: "text"}}})
	_, _ = Tokens.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "ts", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(14 * 24 * 3600),
	})
}

// SaveFile returns (saved, code): code 1 saved, 0 duplicate, 2 error.
func SaveFile(ctx context.Context, m Media) (bool, int) {
	_, err := Files.InsertOne(ctx, m)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return false, 0
		}
		return false, 2
	}
	return true, 1
}

type cacheEntry struct {
	files []Media
	next  int // -1 = none
	total int64
	at    time.Time
}

var (
	cacheMu sync.Mutex
	cache   = map[string]cacheEntry{}
)

const cacheTTL = 60 * time.Second

func cacheGet(k string) (cacheEntry, bool) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	e, ok := cache[k]
	if ok && time.Since(e.at) < cacheTTL {
		return e, true
	}
	return cacheEntry{}, false
}

func cacheSet(k string, e cacheEntry) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	e.at = time.Now()
	cache[k] = e
	if len(cache) > 200 {
		for key, v := range cache {
			if time.Since(v.at) > cacheTTL {
				delete(cache, key)
			}
		}
	}
}

// SearchRegex builds the same pattern the Python bot used.
func SearchRegex(query string) string {
	if query == "" {
		return "."
	}
	hasSpace := false
	for _, r := range query {
		if r == ' ' {
			hasSpace = true
			break
		}
	}
	if !hasSpace {
		return `(\b|[\.\+\-_])` + query + `(\b|[\.\+\-_])`
	}
	out := ""
	for _, r := range query {
		if r == ' ' {
			out += `.*[\s\.\+\-_]`
		} else {
			out += string(r)
		}
	}
	return out
}

// Search returns (files, nextOffset, total). nextOffset == -1 means no more pages.
func Search(ctx context.Context, query, fileType string, maxResults, offset int) ([]Media, int, int64, error) {
	query = trim(query)
	ck := query + "|" + fileType + "|" + itoa(offset) + "|" + itoa(maxResults)
	if e, ok := cacheGet(ck); ok {
		return e.files, e.next, e.total, nil
	}
	pat := SearchRegex(query)
	if _, err := regexp.Compile(pat); err != nil { // RE2 check; Mongo uses PCRE
		return nil, -1, 0, nil
	}
	re := primitive.Regex{Pattern: pat, Options: "i"}
	filter := bson.M{"file_name": re}
	if config.C.UseCaptionFilter {
		filter = bson.M{"$or": bson.A{bson.M{"file_name": re}, bson.M{"caption": re}}}
	}
	if fileType != "" {
		filter["file_type"] = fileType
	}

	var (
		total int64
		files []Media
		cErr  error
		fErr  error
		wg    sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		total, cErr = Files.CountDocuments(ctx, filter)
	}()
	go func() {
		defer wg.Done()
		cur, err := Files.Find(ctx, filter, options.Find().
			SetSort(bson.D{{Key: "$natural", Value: -1}}).SetSkip(int64(offset)).SetLimit(int64(maxResults)))
		if err != nil {
			fErr = err
			return
		}
		fErr = cur.All(ctx, &files)
	}()
	wg.Wait()
	if cErr != nil {
		return nil, -1, 0, cErr
	}
	if fErr != nil {
		return nil, -1, 0, fErr
	}
	restoreNames(files)
	next := offset + maxResults
	if int64(next) > total {
		next = -1
	}
	cacheSet(ck, cacheEntry{files: files, next: next, total: total})
	return files, next, total, nil
}

// FileDetails returns the stored file with this id (or nil).
func FileDetails(ctx context.Context, id string) *Media {
	var m Media
	if err := Files.FindOne(ctx, bson.M{"_id": id}).Decode(&m); err != nil {
		return nil
	}
	restoreNames([]Media{m})
	return &m
}

// Recent returns the newest n files (used for latest movies / series lists).
func Recent(ctx context.Context, n int) ([]Media, error) {
	cur, err := Files.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "$natural", Value: -1}}).SetLimit(int64(n)))
	if err != nil {
		return nil, err
	}
	var out []Media
	return out, cur.All(ctx, &out)
}

func TotalFiles(ctx context.Context) int64 {
	n, _ := Files.CountDocuments(ctx, bson.M{})
	return n
}

func DeleteFiles(ctx context.Context, filter bson.M) int64 {
	r, err := Files.DeleteMany(ctx, filter)
	if err != nil {
		return 0
	}
	return r.DeletedCount
}

// ── website tokens ─────────────────────────────────────────────────────────────
func ClearTokens(ctx context.Context) {
	_, _ = Tokens.DeleteMany(ctx, bson.M{})
}

func SaveTokens(ctx context.Context, tokenToFID map[string]string) {
	now := time.Now().UTC()
	var ops []mongo.WriteModel
	for t, fid := range tokenToFID {
		ops = append(ops, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"_id": t}).
			SetUpdate(bson.M{"$set": bson.M{"fid": fid, "ts": now}}).SetUpsert(true))
	}
	if len(ops) > 0 {
		_, _ = Tokens.BulkWrite(ctx, ops, options.BulkWrite().SetOrdered(false))
	}
}

// ResolveToken: token -> telegram file id ("" if unknown).
func ResolveToken(ctx context.Context, token string) string {
	if token == "" || len(token) > 32 {
		return ""
	}
	for _, r := range token {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return ""
		}
	}
	var d struct {
		FID string `bson:"fid"`
	}
	if err := Tokens.FindOne(ctx, bson.M{"_id": token}).Decode(&d); err != nil {
		return ""
	}
	return d.FID
}
