// Package web serves the public website (site/), the Telegram Mini App (miniapp/) and their JSON APIs.
// Routes are the same as the old aiohttp server, so site/ and miniapp/ front-end files work unchanged.
package web

import (
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/config"
	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
	"github.com/GouthamSER/KuttuBot-Go/internal/poster"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
)

// ErrUserUnreachable: user never started the bot / blocked it.
var ErrUserUnreachable = errors.New("user unreachable")

// Bot is what the web server needs from the Telegram side.
type Bot interface {
	// SendFile sends one stored file to the user's PM; deleteLater schedules the auto-delete.
	SendFile(ctx context.Context, userID int64, m *db.Media, s db.Settings) (deleteLater func(), err error)
	IsSubscribed(ctx context.Context, userID int64) bool
}

type Server struct {
	Bot     Bot
	SiteDir string // folder that holds index.html, sw.js, manifest.webmanifest, icons/
	AppDir  string // folder that holds the mini app index.html

	rlMu     sync.Mutex
	hits     map[string][]time.Time
	sendMu   sync.Mutex
	lastSend map[int64]time.Time
}

func New(bot Bot) *Server {
	return &Server{Bot: bot, SiteDir: "site", AppDir: "miniapp", hits: map[string][]time.Time{}, lastSend: map[int64]time.Time{}}
}

const (
	rateLimit      = 60
	rateWindow     = 60 * time.Second
	pageSize       = 30
	moviePageSize  = 100
	movieMaxPages  = 3
	movieMaxFiles  = 300
	searchMaxPages = 3
	maxKeys        = 6
	maxSend        = 20
	sendCooldown   = 3 * time.Second
	initDataMaxAge = 24 * 3600
)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.sitePage)
	mux.HandleFunc("GET /m/{slug}", s.sharePage)
	mux.HandleFunc("GET /s/{slug}", s.sharePage)
	mux.HandleFunc("GET /sw.js", s.pwaFile("sw.js", "application/javascript", map[string]string{"Cache-Control": "no-cache", "Service-Worker-Allowed": "/"}))
	mux.HandleFunc("GET /manifest.webmanifest", s.pwaFile("manifest.webmanifest", "application/manifest+json", map[string]string{"Cache-Control": "public, max-age=3600"}))
	mux.HandleFunc("GET /icons/{name}", s.icon)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /api/config", s.apiConfig)
	mux.HandleFunc("GET /api/stats", s.apiStats)
	mux.HandleFunc("GET /api/search", s.apiSearch)
	mux.HandleFunc("POST /api/movie", s.apiMovie)
	mux.HandleFunc("GET /app", s.appPage)
	mux.HandleFunc("POST /app/api/search", s.appSearch)
	mux.HandleFunc("POST /app/api/movie", s.appMovie)
	mux.HandleFunc("POST /app/api/send", s.appSend)
	return gz(mux)
}

// ── helpers ────────────────────────────────────────────────────────────────────
type gzw struct {
	http.ResponseWriter
	zw *gzip.Writer
}

func (g gzw) Write(b []byte) (int, error) { return g.zw.Write(b) }

// gz compresses JSON/HTML answers.
func gz(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Method == "HEAD" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		zw := gzip.NewWriter(w)
		defer zw.Close()
		next.ServeHTTP(gzw{w, zw}, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any, hdr ...string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	for i := 0; i+1 < len(hdr); i += 2 {
		w.Header().Set(hdr[i], hdr[i+1])
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, msg string, status int) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func ip(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(strings.Split(f, ",")[0])
	}
	h := r.RemoteAddr
	if i := strings.LastIndex(h, ":"); i > 0 {
		h = h[:i]
	}
	return h
}

func (s *Server) limited(r *http.Request) bool {
	s.rlMu.Lock()
	defer s.rlMu.Unlock()
	now := time.Now()
	k := ip(r)
	q := s.hits[k]
	for len(q) > 0 && now.Sub(q[0]) > rateWindow {
		q = q[1:]
	}
	if len(q) >= rateLimit {
		s.hits[k] = q
		return true
	}
	s.hits[k] = append(q, now)
	if len(s.hits) > 5000 {
		for key, v := range s.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > rateWindow {
				delete(s.hits, key)
			}
		}
	}
	return false
}

func token(fid string) string {
	h := sha1.Sum([]byte(fid))
	return hex.EncodeToString(h[:])[:16]
}

var regexMeta = regexp.MustCompile(`[\\^$.*+?{}\[\]|()]`)

func cleanQuery(q string) string {
	r := []rune(q)
	if len(r) > 100 {
		r = r[:100]
	}
	return strings.Join(strings.Fields(regexMeta.ReplaceAllString(string(r), " ")), " ")
}

func toOffset(v any) int {
	switch x := v.(type) {
	case float64:
		if x > 0 {
			return int(x)
		}
	case string:
		if n, err := strconv.Atoi(x); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

func nstr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func nnum(f float64) any {
	if f == 0 {
		return nil
	}
	return f
}

// ── search / movie core (shared by site + mini app) ───────────────────────────
type movieCard struct {
	MKey   string   `json:"mkey"`
	Key    string   `json:"key"`
	Keys   []string `json:"keys"`
	Q      string   `json:"q"`
	Qs     []string `json:"qs"`
	Title  string   `json:"title"`
	Year   string   `json:"year"`
	Kind   string   `json:"kind"`
	Thumb  any      `json:"thumb"`
	Rating any      `json:"rating"`
	year   string
}

func yearsCompatible(a, b string) bool { return a == "" || b == "" || a == b }

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func searchCore(ctx context.Context, query string, offset int) (map[string]any, error) {
	query = cleanQuery(query)
	var (
		groups []names.Parsed
		seen   = map[string]bool{}
		cursor = offset
		next   = -1
		total  int64
	)
	for i := 0; i < searchMaxPages; i++ {
		files, n, t, err := db.Search(ctx, query, "", pageSize, cursor)
		if err != nil {
			return nil, err
		}
		next, total = n, t
		for _, f := range files {
			p := names.Parse(f.FileName)
			if p.IsVideo && !seen[p.Key] {
				seen[p.Key] = true
				groups = append(groups, p)
			}
		}
		if len(groups) > 0 || next < 0 || len(files) == 0 {
			break
		}
		cursor = next
	}
	items := make([]poster.Item, len(groups))
	for i, p := range groups {
		items[i] = poster.Item{Title: p.Title, Year: p.Year, Kind: p.Kind}
	}
	infos := poster.GetMany(items, 3*time.Second)

	movies := []*movieCard{}
	byIdent := map[string][]*movieCard{}
	for i, p := range groups {
		info := infos[i]
		if info == nil {
			info = &poster.Info{}
		}
		ident := info.IMDbID
		if ident == "" && info.Source != "" && info.Title != "" {
			ident = "t:" + names.Norm(info.Title)
		}
		var target *movieCard
		if ident != "" {
			for _, m := range byIdent[ident] {
				if yearsCompatible(m.year, p.Year) {
					target = m
					break
				}
			}
		}
		if target != nil {
			if !contains(target.Keys, p.Key) && len(target.Keys) < maxKeys {
				target.Keys = append(target.Keys, p.Key)
			}
			if !contains(target.Qs, p.Title) && len(target.Qs) < maxKeys {
				target.Qs = append(target.Qs, p.Title)
			}
			if target.Thumb == nil && info.Thumb != "" {
				target.Thumb = info.Thumb
			}
			continue
		}
		mkey := p.Key
		if ident != "" {
			mkey = ident + "|" + p.Year
		}
		title := info.Title
		if title == "" {
			title = p.Title
		}
		year := info.Year
		if year == "" {
			year = p.Year
		}
		m := &movieCard{MKey: mkey, Key: p.Key, Keys: []string{p.Key}, Q: p.Title, Qs: []string{p.Title},
			Title: title, Year: year, Kind: p.Kind, Thumb: nstr(info.Thumb), Rating: nnum(info.Rating), year: p.Year}
		movies = append(movies, m)
		if ident != "" {
			byIdent[ident] = append(byIdent[ident], m)
		}
	}
	var nextOut any
	if next >= 0 {
		nextOut = next
	}
	return map[string]any{"ok": true, "movies": movies, "next_offset": nextOut, "total": total}, nil
}

func strList(v any, single any, clean bool) []string {
	var items []any
	if l, ok := v.([]any); ok {
		items = l
	} else {
		items = []any{single}
	}
	var out []string
	for _, x := range items {
		s, _ := x.(string)
		if clean {
			s = cleanQuery(s)
		} else if r := []rune(s); len(r) > 200 {
			s = string(r[:200])
		}
		if s != "" && !contains(out, s) {
			out = append(out, s)
		}
	}
	if len(out) > maxKeys {
		out = out[:maxKeys]
	}
	return out
}

type movieFile struct {
	ID, Name string
	Size     int64
	pretty   string
}

// movieCore returns nil when the request names no movie.
func movieCore(ctx context.Context, body map[string]any) (map[string]any, []db.Media, error) {
	keys := strList(body["keys"], body["key"], false)
	qs := strList(body["qs"], body["q"], true)
	if len(keys) == 0 || len(qs) == 0 {
		return nil, nil, nil
	}
	keyset := map[string]bool{}
	for _, k := range keys {
		keyset[k] = true
	}
	gYear, gKind := "", "series"
	if i := strings.Index(keys[0], "|"); i >= 0 {
		gYear, gKind = keys[0][i+1:], "movie"
	}
	infoCh := make(chan poster.Info, 1)
	go func() { infoCh <- poster.Get(qs[0], gYear, gKind, true) }()

	batches := make([][]db.Media, len(qs))
	errs := make([]error, len(qs))
	var wg sync.WaitGroup
	for i, q := range qs {
		wg.Add(1)
		go func(i int, q string) {
			defer wg.Done()
			offset := 0
			for p := 0; p < movieMaxPages; p++ {
				files, next, _, err := db.Search(ctx, q, "", moviePageSize, offset)
				if err != nil {
					errs[i] = err
					return
				}
				for _, f := range files {
					if keyset[names.Parse(f.FileName).Key] {
						batches[i] = append(batches[i], f)
					}
				}
				if next < 0 || len(files) == 0 {
					break
				}
				offset = next
			}
		}(i, q)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return nil, nil, e
		}
	}

	var matched []db.Media
	seenIDs, seenSig := map[string]bool{}, map[string]bool{}
	for _, b := range batches {
		for _, f := range b {
			sig := strings.Join(strings.Fields(strings.ToLower(f.FileName)), " ") + "|" + strconv.FormatInt(f.FileSize, 10)
			if seenIDs[f.FileID] || seenSig[sig] {
				continue
			}
			seenIDs[f.FileID], seenSig[sig] = true, true
			matched = append(matched, f)
		}
	}
	if len(matched) > movieMaxFiles {
		matched = matched[:movieMaxFiles]
	}
	if len(matched) == 0 {
		return map[string]any{"ok": true, "info": nil, "files": []any{}}, nil, nil
	}
	lead := matched[0]
	for _, f := range matched {
		if names.Parse(f.FileName).Key == keys[0] {
			lead = f
			break
		}
	}
	p := names.Parse(lead.FileName)
	info := <-infoCh
	if p.Kind == "series" {
		sortByName(matched)
	}
	genres := info.Genres
	if genres == nil {
		genres = []string{}
	}
	files := make([]map[string]any, len(matched))
	for i, f := range matched {
		files[i] = map[string]any{"id": f.FileID, "name": f.FileName, "size": names.Size(f.FileSize)}
	}
	title, year := info.Title, info.Year
	if title == "" {
		title = p.Title
	}
	if year == "" {
		year = p.Year
	}
	return map[string]any{"ok": true, "info": map[string]any{
		"title": title, "year": year, "kind": p.Kind, "poster": nstr(info.Poster), "thumb": nstr(info.Thumb),
		"rating": nnum(info.Rating), "genres": genres, "plot": info.Plot, "runtime": info.Runtime,
	}, "files": files}, matched, nil
}

func sortByName(m []db.Media) {
	for i := 1; i < len(m); i++ {
		for j := i; j > 0 && strings.ToLower(m[j].FileName) < strings.ToLower(m[j-1].FileName); j-- {
			m[j], m[j-1] = m[j-1], m[j]
		}
	}
}

// ── public website ─────────────────────────────────────────────────────────────
func (s *Server) readSite() ([]byte, error) {
	return os.ReadFile(filepath.Join(s.SiteDir, "index.html"))
}

func (s *Server) sitePage(w http.ResponseWriter, r *http.Request) {
	b, err := s.readSite()
	if err != nil {
		writeJSON(w, 200, "KuttuBot is running")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

var (
	botUA    = regexp.MustCompile(`(?i)telegrambot|whatsapp|facebookexternalhit|twitterbot|discordbot|slackbot|linkedinbot|skypeuripreview`)
	slugYear = regexp.MustCompile(`^(.+)-((?:19|20)\d{2})$`)
	slugBad  = regexp.MustCompile(`[^a-z0-9-]`)
)

func titleCase(s string) string {
	w := strings.Fields(s)
	for i, x := range w {
		w[i] = strings.ToUpper(x[:1]) + strings.ToLower(x[1:])
	}
	return strings.Join(w, " ")
}

func (s *Server) sharePage(w http.ResponseWriter, r *http.Request) {
	b, err := s.readSite()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	page := string(b)
	kind := "movie"
	if strings.HasPrefix(r.URL.Path, "/s/") {
		kind = "series"
	}
	slug := slugBad.ReplaceAllString(strings.ToLower(r.PathValue("slug")), "")
	if len(slug) > 100 {
		slug = slug[:100]
	}
	title, year := slug, ""
	if kind == "movie" {
		if m := slugYear.FindStringSubmatch(slug); m != nil {
			title, year = m[1], m[2]
		}
	}
	title = titleCase(strings.TrimSpace(strings.ReplaceAll(title, "-", " ")))
	if title != "" {
		image := ""
		if botUA.MatchString(r.UserAgent()) {
			ch := make(chan poster.Info, 1)
			go func() { ch <- poster.Get(title, year, kind, false) }()
			select {
			case info := <-ch:
				image = info.Poster
				if image == "" {
					image = info.Thumb
				}
			case <-time.After(2500 * time.Millisecond):
			}
		}
		label := title
		if year != "" {
			label = title + " (" + year + ")"
		}
		tags := `<meta property="og:type" content="website"><meta property="og:site_name" content="KuttuBot">` +
			`<meta property="og:title" content="` + html.EscapeString(label) + ` — KuttuBot">` +
			`<meta property="og:description" content="Poster, details and files for ` + html.EscapeString(label) + `. Get it in Telegram with one tap.">`
		if image != "" {
			tags += `<meta property="og:image" content="` + html.EscapeString(image) + `"><meta name="twitter:card" content="summary_large_image">`
		}
		page = strings.Replace(page, "</head>", tags+"</head>", 1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write([]byte(page))
}

func (s *Server) pwaFile(rel, ctype string, hdr map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := os.ReadFile(filepath.Join(s.SiteDir, rel))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		for k, v := range hdr {
			w.Header().Set(k, v)
		}
		w.Header().Set("Content-Type", ctype)
		w.Write(b)
	}
}

var iconRe = regexp.MustCompile(`^[a-z0-9-]+\.png$`)

func (s *Server) icon(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !iconRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(filepath.Join(s.SiteDir, "icons", name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(b)
}

func (s *Server) apiConfig(w http.ResponseWriter, r *http.Request) {
	n := state.BName
	if n == "" {
		n = "KuttuBot"
	}
	writeJSON(w, 200, map[string]string{"bot": state.UName, "name": n}, "Cache-Control", "public, max-age=300")
}

func (s *Server) apiStats(w http.ResponseWriter, r *http.Request) {
	c := db.CachedCounts(detached(r))
	writeJSON(w, 200, map[string]int64{"files": c.Files, "users": c.Users, "chats": c.Chats}, "Cache-Control", "public, max-age=60")
}

func (s *Server) apiSearch(w http.ResponseWriter, r *http.Request) {
	if s.limited(r) {
		errJSON(w, "Too many requests, slow down a little", 429)
		return
	}
	data, err := searchCore(detached(r), r.URL.Query().Get("q"), toOffset(r.URL.Query().Get("offset")))
	if err != nil {
		log.Printf("site search failed: %v", err)
		errJSON(w, "Database is busy. Try again.", 500)
		return
	}
	writeJSON(w, 200, data, "Cache-Control", "public, max-age=60")
}

func readBody(r *http.Request) map[string]any {
	var m map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(&m); err != nil {
		return nil
	}
	return m
}

func (s *Server) apiMovie(w http.ResponseWriter, r *http.Request) {
	if s.limited(r) {
		errJSON(w, "Too many requests, slow down a little", 429)
		return
	}
	body := readBody(r)
	if body == nil {
		errJSON(w, "Bad request", 400)
		return
	}
	data, files, err := movieCore(detached(r), body)
	if err != nil {
		log.Printf("site movie failed: %v", err)
		errJSON(w, "Could not load files right now.", 500)
		return
	}
	if data == nil {
		errJSON(w, "Missing movie", 400)
		return
	}
	// the site never sees Telegram file ids: each file gets a short token stored in Mongo
	toks := map[string]string{}
	out := make([]map[string]any, len(files))
	for i, f := range files {
		t := token(f.FileID)
		toks[t] = f.FileID
		out[i] = map[string]any{"id": t, "name": f.FileName, "size": names.Size(f.FileSize)}
	}
	db.SaveTokens(detached(r), toks)
	data["files"] = out
	writeJSON(w, 200, data)
}

// ── Telegram Mini App ──────────────────────────────────────────────────────────
func (s *Server) appPage(w http.ResponseWriter, r *http.Request) {
	b, err := os.ReadFile(filepath.Join(s.AppDir, "index.html"))
	if err != nil {
		http.Error(w, "Mini app files missing (miniapp/index.html)", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

// ValidateInitData returns the Telegram user id when initData is genuine and fresh, else 0.
func ValidateInitData(initData, botToken string, maxAge int64) int64 {
	if initData == "" || botToken == "" {
		return 0
	}
	vals, err := parseQuery(initData)
	if err != nil {
		return 0
	}
	got, ok := vals["hash"]
	if !ok {
		return 0
	}
	delete(vals, "hash")
	if !hmacOK(vals, botToken, got) {
		return 0
	}
	ad, err := strconv.ParseInt(vals["auth_date"], 10, 64)
	if err != nil || time.Now().Unix()-ad > maxAge {
		return 0
	}
	var u struct {
		ID *int64 `json:"id"`
	}
	var raw struct {
		User json.RawMessage `json:"user"`
	}
	_ = raw
	if err := json.Unmarshal([]byte(vals["user"]), &u); err != nil || u.ID == nil {
		return 0
	}
	return *u.ID
}

func (s *Server) auth(w http.ResponseWriter, r *http.Request) (int64, map[string]any, bool) {
	body := readBody(r)
	if body == nil {
		errJSON(w, "Bad request", 400)
		return 0, nil, false
	}
	initData, _ := body["init_data"].(string)
	uid := ValidateInitData(initData, config.C.BotToken, initDataMaxAge)
	if uid == 0 {
		errJSON(w, "Open this app from the bot in Telegram", 401)
		return 0, nil, false
	}
	if state.IsBannedUser(uid) {
		errJSON(w, "You are banned from using this bot", 403)
		return 0, nil, false
	}
	return uid, body, true
}

func (s *Server) appSearch(w http.ResponseWriter, r *http.Request) {
	_, body, ok := s.auth(w, r)
	if !ok {
		return
	}
	q, _ := body["query"].(string)
	data, err := searchCore(detached(r), q, toOffset(body["offset"]))
	if err != nil {
		errJSON(w, "Database is busy. Try again.", 500)
		return
	}
	writeJSON(w, 200, data)
}

func (s *Server) appMovie(w http.ResponseWriter, r *http.Request) {
	_, body, ok := s.auth(w, r)
	if !ok {
		return
	}
	data, _, err := movieCore(detached(r), body)
	if err != nil {
		errJSON(w, "Could not load files right now.", 500)
		return
	}
	if data == nil {
		errJSON(w, "Missing movie", 400)
		return
	}
	writeJSON(w, 200, data)
}

func (s *Server) appSend(w http.ResponseWriter, r *http.Request) {
	uid, body, ok := s.auth(w, r)
	if !ok {
		return
	}
	raw, _ := body["ids"].([]any)
	if len(raw) == 0 {
		errJSON(w, "No files selected", 400)
		return
	}
	var ids []string
	for _, x := range raw {
		if id, ok := x.(string); ok && len(id) > 0 && len(id) <= 512 && !contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) > maxSend {
		ids = ids[:maxSend]
	}
	if len(ids) == 0 {
		errJSON(w, "No valid files selected", 400)
		return
	}
	s.sendMu.Lock()
	if time.Since(s.lastSend[uid]) < sendCooldown {
		s.sendMu.Unlock()
		errJSON(w, "Slow down, try again in a few seconds", 429)
		return
	}
	s.lastSend[uid] = time.Now()
	s.sendMu.Unlock()

	ctx := detached(r)
	if config.C.AuthChannel != "" && !s.Bot.IsSubscribed(ctx, uid) {
		errJSON(w, "Join the update channel first, then try again", 403)
		return
	}
	set := state.GetSettings(ctx, uid)
	sent := 0
	for _, id := range ids {
		m := db.FileDetails(ctx, id)
		if m == nil {
			continue
		}
		del, err := s.Bot.SendFile(ctx, uid, m, set)
		if errors.Is(err, ErrUserUnreachable) {
			errJSON(w, "Start the bot in Telegram first (send /start), then retry", 403)
			return
		}
		if err != nil {
			log.Printf("miniapp send failed: %v", err)
			continue
		}
		sent++
		if del != nil {
			del()
		}
	}
	if sent == 0 {
		errJSON(w, "Could not send the files", 500)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "sent": sent, "requested": len(ids), "delete_after": config.C.AutoDeleteTime})
}

// detached keeps the request values but ignores client disconnects, so a cancelled browser request
// does not abort a running Mongo query ("context canceled") or poison the shared search cache.
func detached(r *http.Request) context.Context { return context.WithoutCancel(r.Context()) }
