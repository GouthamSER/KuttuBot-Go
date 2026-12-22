package db

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/GouthamSER/KuttuBot-Go/internal/names"
)

// Usage is the database size breakdown in bytes.
type Usage struct {
	Data, Storage, Index int64
}

// Used is what counts against a free-tier quota (storage + indexes).
func (u Usage) Used() int64 { return u.Storage + u.Index }

func num(v any) int64 {
	switch n := v.(type) {
	case int32:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	}
	return 0
}

// DBUsage runs dbStats.
func DBUsage(ctx context.Context) (Usage, bool) {
	var r bson.M
	if err := DB.RunCommand(ctx, bson.D{{Key: "dbstats", Value: 1}}).Decode(&r); err != nil {
		return Usage{}, false
	}
	return Usage{Data: num(r["dataSize"]), Storage: num(r["storageSize"]), Index: num(r["indexSize"])}, true
}

// Counts is a cached snapshot used by the public site stats.
type Counts struct {
	Files, Users, Chats int64
}

var (
	cntMu   sync.Mutex
	cntVal  Counts
	cntTime time.Time
)

// CachedCounts returns totals, refreshed at most once a minute.
func CachedCounts(ctx context.Context) Counts {
	cntMu.Lock()
	defer cntMu.Unlock()
	if time.Since(cntTime) < time.Minute && cntVal.Files > 0 {
		return cntVal
	}
	cntVal = Counts{Files: estimate(ctx, Files), Users: TotalUsers(ctx), Chats: TotalChats(ctx)}
	cntTime = time.Now()
	return cntVal
}

// ── fuzzy title lookup ────────────────────────────────────────────────────────
func lev(a, b []rune) int {
	if len(a) == 0 {
		return len(b)
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// FuzzyTitles finds titles in OUR files close to a misspelled query. It only
// scans names that share the first letters with the query, so memory stays low.
func FuzzyTitles(ctx context.Context, query string, n int) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	qr := []rune(q)
	if len(qr) < 4 {
		return nil
	}
	pre := string(qr[:3])
	re := primitive.Regex{Pattern: `(^|[\s\.\+\-_\[\(])` + regexp.QuoteMeta(pre), Options: "i"}
	cur, err := Files.Find(ctx, bson.M{"file_name": re},
		options.Find().SetProjection(bson.M{"file_name": 1}).SetLimit(600))
	if err != nil {
		return nil
	}
	var rows []Media
	if cur.All(ctx, &rows) != nil {
		return nil
	}
	type cand struct {
		t string
		d int
	}
	seen := map[string]bool{}
	var cs []cand
	limit := max(2, len(qr)/3)
	for _, f := range restoreCopy(rows) {
		t := strings.ToLower(strings.TrimSpace(names.Parse(f.FileName).Title))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		tr := []rune(t)
		d := lev(qr, tr)
		if len(tr) > len(qr) { // user may have typed only the start of a long title
			if d2 := lev(qr, tr[:len(qr)]); d2+1 < d {
				d = d2 + 1
			}
		}
		if d > 0 && d <= limit {
			cs = append(cs, cand{t, d})
		}
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
	var out []string
	for i := 0; i < len(cs) && i < n; i++ {
		out = append(out, cs[i].t)
	}
	return out
}

func restoreCopy(in []Media) []Media {
	out := append([]Media(nil), in...)
	restoreNames(out)
	return out
}

func estimate(ctx context.Context, c interface {
	EstimatedDocumentCount(context.Context, ...*options.EstimatedDocumentCountOptions) (int64, error)
}) int64 {
	n, _ := c.EstimatedDocumentCount(ctx)
	return n
}
