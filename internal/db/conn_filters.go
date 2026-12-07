package db

import (
	"context"
	"strconv"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ── connections (collection "CONNECTION") ─────────────────────────────────────
// The Python bot stored every id as a STRING (_id, group_id, active_group); we keep that format.
type connDoc struct {
	ID           string `bson:"_id"`
	GroupDetails []struct {
		GroupID string `bson:"group_id"`
	} `bson:"group_details"`
	ActiveGroup *string `bson:"active_group"`
}

func getConn(ctx context.Context, user int64) *connDoc {
	var d connDoc
	if err := Conns.FindOne(ctx, bson.M{"_id": itoa64(user)}).Decode(&d); err != nil {
		return nil
	}
	return &d
}

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func AddConnection(ctx context.Context, group, user int64) bool {
	g, u := itoa64(group), itoa64(user)
	d := getConn(ctx, user)
	if d != nil {
		for _, x := range d.GroupDetails {
			if x.GroupID == g {
				return false
			}
		}
		_, err := Conns.UpdateOne(ctx, bson.M{"_id": u}, bson.M{
			"$push": bson.M{"group_details": bson.M{"group_id": g}},
			"$set":  bson.M{"active_group": g},
		})
		return err == nil
	}
	_, err := Conns.InsertOne(ctx, bson.M{
		"_id": u, "group_details": bson.A{bson.M{"group_id": g}}, "active_group": g,
	})
	return err == nil
}

// ActiveConnection returns 0 when none.
func ActiveConnection(ctx context.Context, user int64) int64 {
	d := getConn(ctx, user)
	if d == nil || d.ActiveGroup == nil {
		return 0
	}
	return atoi64(*d.ActiveGroup)
}

func AllConnections(ctx context.Context, user int64) []int64 {
	d := getConn(ctx, user)
	if d == nil {
		return nil
	}
	var out []int64
	for _, x := range d.GroupDetails {
		out = append(out, atoi64(x.GroupID))
	}
	return out
}

func IfActive(ctx context.Context, user, group int64) bool {
	d := getConn(ctx, user)
	return d != nil && d.ActiveGroup != nil && *d.ActiveGroup == itoa64(group)
}

func MakeActive(ctx context.Context, user, group int64) bool {
	r, err := Conns.UpdateOne(ctx, bson.M{"_id": itoa64(user)}, bson.M{"$set": bson.M{"active_group": itoa64(group)}})
	return err == nil && r.ModifiedCount != 0
}

func MakeInactive(ctx context.Context, user int64) bool {
	r, err := Conns.UpdateOne(ctx, bson.M{"_id": itoa64(user)}, bson.M{"$set": bson.M{"active_group": nil}})
	return err == nil && r.ModifiedCount != 0
}

func DeleteConnection(ctx context.Context, user, group int64) bool {
	u, g := itoa64(user), itoa64(group)
	r, err := Conns.UpdateOne(ctx, bson.M{"_id": u}, bson.M{"$pull": bson.M{"group_details": bson.M{"group_id": g}}})
	if err != nil || r.ModifiedCount == 0 {
		return false
	}
	d := getConn(ctx, user)
	if d == nil {
		return true
	}
	if len(d.GroupDetails) >= 1 {
		if d.ActiveGroup != nil && *d.ActiveGroup == g {
			prev := d.GroupDetails[len(d.GroupDetails)-1].GroupID
			_, _ = Conns.UpdateOne(ctx, bson.M{"_id": u}, bson.M{"$set": bson.M{"active_group": prev}})
		}
	} else {
		_, _ = Conns.UpdateOne(ctx, bson.M{"_id": u}, bson.M{"$set": bson.M{"active_group": nil}})
	}
	return true
}

// ── filters (one collection per group, named by group id) ─────────────────────
type Filter struct {
	Text  string `bson:"text"`
	Reply string `bson:"reply"`
	Btn   string `bson:"btn"`
	File  string `bson:"file"`
	Alert string `bson:"alert"`
}

func AddFilter(ctx context.Context, group int64, text, reply, btn, file, alert string) {
	col := DB.Collection(itoa64(group))
	_, _ = col.UpdateOne(ctx, bson.M{"text": text},
		bson.M{"$set": bson.M{"text": text, "reply": reply, "btn": btn, "file": file, "alert": alert}},
		options.Update().SetUpsert(true))
}

// FindFilter returns nil when there is no filter with this name.
func FindFilter(ctx context.Context, group int64, name string) *Filter {
	var f Filter
	if err := DB.Collection(itoa64(group)).FindOne(ctx, bson.M{"text": name}).Decode(&f); err != nil {
		return nil
	}
	return &f
}

func GetFilters(ctx context.Context, group int64) []string {
	cur, err := DB.Collection(itoa64(group)).Find(ctx, bson.M{})
	if err != nil {
		return nil
	}
	var fs []Filter
	_ = cur.All(ctx, &fs)
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.Text)
	}
	return out
}

func DeleteFilter(ctx context.Context, group int64, text string) bool {
	col := DB.Collection(itoa64(group))
	n, _ := col.CountDocuments(ctx, bson.M{"text": text})
	if n == 1 {
		_, _ = col.DeleteOne(ctx, bson.M{"text": text})
		return true
	}
	return false
}

// DeleteAllFilters returns false when the group has no filter collection.
func DeleteAllFilters(ctx context.Context, group int64) bool {
	names, _ := DB.ListCollectionNames(ctx, bson.M{"name": itoa64(group)})
	if len(names) == 0 {
		return false
	}
	return DB.Collection(itoa64(group)).Drop(ctx) == nil
}

func CountFilters(ctx context.Context, group int64) int64 {
	n, _ := DB.Collection(itoa64(group)).CountDocuments(ctx, bson.M{})
	return n
}

// FilterStats = (number of filter collections, total filters).
func FilterStats(ctx context.Context) (int, int64) {
	names, _ := DB.ListCollectionNames(ctx, bson.M{})
	var cols []string
	for _, n := range names {
		if n != "CONNECTION" {
			cols = append(cols, n)
		}
	}
	var total int64
	for _, n := range cols {
		c, _ := DB.Collection(n).CountDocuments(ctx, bson.M{})
		total += c
	}
	return len(cols), total
}
