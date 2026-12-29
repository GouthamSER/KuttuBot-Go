package db

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// FileMeta is what mediainfo found inside a file. Stored in its own collection (not in `files`),
// so the Python bot, which reads the same database, never sees unknown fields.
type FileMeta struct {
	ID      string `bson:"_id"`
	Quality string `bson:"quality"`
	Lang    string `bson:"lang"`
	Sub     string `bson:"sub"`
	TS      int64  `bson:"ts"`
}

func GetFileMeta(ctx context.Context, fileID string) (*FileMeta, bool) {
	var m FileMeta
	if err := DB.Collection("file_meta").FindOne(ctx, bson.M{"_id": fileID}).Decode(&m); err != nil {
		return nil, false
	}
	return &m, true
}

func SaveFileMeta(ctx context.Context, m FileMeta) {
	m.TS = time.Now().Unix()
	_, _ = DB.Collection("file_meta").ReplaceOne(ctx, bson.M{"_id": m.ID}, m, options.Replace().SetUpsert(true))
}
