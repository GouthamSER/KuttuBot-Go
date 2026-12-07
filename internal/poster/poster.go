// Package poster finds posters + details for a movie/series title.
// Source order: IMDb (suggestion API, no key) -> OMDb (OMDB_API_KEY) -> TMDB (TMDB_API_KEY).
// Titles are matched strictly ("Eyes" is not "Private Eyes"). Results (and misses) are cached in memory.
package poster

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/config"
	"github.com/GouthamSER/KuttuBot-Go/internal/names"
)

type Info struct {
	Poster  string   `json:"poster"`
	Thumb   string   `json:"thumb"`
	Source  string   `json:"source"`
	Title   string   `json:"title"`
	Year    string   `json:"year"`
	Rating  float64  `json:"rating"`
	Genres  []string `json:"genres"`
	Plot    string   `json:"plot"`
	Runtime string   `json:"runtime"`
	IMDbID  string   `json:"imdb_id"`
}

const (
	hitTTL      = 24 * time.Hour
	missTTL     = time.Hour
	cacheMax    = 2000
	httpTimeout = 8 * time.Second
	ua          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"
)

var (
	httpc = &http.Client{Timeout: httpTimeout}
	sem   = make(chan struct{}, 6)

	mu       sync.Mutex
	cache    = map[string]cached{}
	inflight = map[string]*call{}
)

type cached struct {
	exp  time.Time
	info Info
}
type call struct {
	done chan struct{}
	info Info
}

func init() {
	if p := config.C.IMDBProxy; p != "" {
		if u, err := url.Parse(p); err == nil {
			httpc.Transport = &http.Transport{Proxy: http.ProxyURL(u)}
		}
	}
}

// ── title matching ─────────────────────────────────────────────────────────────
func normTitle(t string) string {
	t = names.Norm(t)
	if strings.HasPrefix(t, "the") && len(t) > 6 {
		return t[3:]
	}
	return t
}

func lev(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// SameTitle: exact, or a tiny typo difference (~0.9 similarity). "Eyes" != "Private Eyes".
func SameTitle(a, b string) bool {
	x, y := normTitle(a), normTitle(b)
	if x == "" || y == "" {
		return false
	}
	if x == y {
		return true
	}
	m := max(len([]rune(x)), len([]rune(y)))
	return 1-float64(lev(x, y))/float64(m) >= 0.9
}

type cand struct {
	title, year string
	idx         int
}

// pick returns the index of the best candidate or -1.
func pick(cs []cand, title, year string) int {
	var good []cand
	for _, c := range cs {
		if SameTitle(c.title, title) {
			good = append(good, c)
		}
	}
	if len(good) == 0 {
		return -1
	}
	if y, err := strconv.Atoi(year); err == nil {
		best, bestD := -1, 1<<30
		for _, c := range good {
			if len(c.year) >= 4 {
				if cy, err := strconv.Atoi(c.year[:4]); err == nil {
					d := cy - y
					if d < 0 {
						d = -d
					}
					if d < bestD {
						best, bestD = c.idx, d
					}
				}
			}
		}
		if best >= 0 {
			return best
		}
	}
	return good[0].idx
}

// ── image sizes ────────────────────────────────────────────────────────────────
// IMDb images look like "...@._V1_SX300.jpg": drop the size suffix for the original, add ours for a thumbnail.
func imdbSizes(u string) (string, string) {
	if u == "" || u == "N/A" {
		return "", ""
	}
	i := strings.Index(u, "._V1_")
	dot := strings.LastIndex(u, ".")
	if i < 0 || dot <= i {
		return u, u
	}
	ext := u[dot:]
	return u[:i] + ext, u[:i] + "._V1_SX500" + ext
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

func getJSON(ctx context.Context, u string, v any) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("http %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// ── source 1: IMDb suggestion API ─────────────────────────────────────────────
type sugg struct {
	D []struct {
		ID string `json:"id"`
		L  string `json:"l"`
		Q  string `json:"q"`
		Y  int    `json:"y"`
		I  struct {
			URL string `json:"imageUrl"`
		} `json:"i"`
	} `json:"d"`
}

func imdbSearch(ctx context.Context, title, year, kind string) (*Info, error) {
	q := strings.ToLower(strings.TrimSpace(title))
	if q == "" {
		return nil, nil
	}
	var first rune = '_'
	for _, r := range q {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			first = r
		}
		break
	}
	var s sugg
	u := fmt.Sprintf("https://v3.sg.media-imdb.com/suggestion/%c/%s.json", first, url.PathEscape(q))
	if err := getJSON(ctx, u, &s); err != nil {
		return nil, err
	}
	var cs []cand
	var idx []int
	for i, d := range s.D {
		if !strings.HasPrefix(d.ID, "tt") {
			continue
		}
		isSeries := strings.Contains(strings.ToLower(d.Q), "series")
		if (kind == "series") != isSeries {
			continue
		}
		y := ""
		if d.Y > 0 {
			y = strconv.Itoa(d.Y)
		}
		cs = append(cs, cand{d.L, y, len(idx)})
		idx = append(idx, i)
	}
	yr := year
	if kind == "series" {
		yr = ""
	}
	p := pick(cs, title, yr)
	if p < 0 {
		return nil, nil
	}
	d := s.D[idx[p]]
	full, thumb := imdbSizes(d.I.URL)
	y := ""
	if d.Y > 0 {
		y = strconv.Itoa(d.Y)
	}
	return &Info{Poster: full, Thumb: thumb, Source: "imdb", Title: d.L, Year: firstNonEmpty(y, year), IMDbID: d.ID}, nil
}

var ldJSON = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
var isoDur = regexp.MustCompile(`PT(?:(\d+)H)?(?:(\d+)M)?`)

// imdbDetails reads plot / genres / runtime / rating from the title page JSON-LD.
func imdbDetails(ctx context.Context, id string) (*Info, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://www.imdb.com/title/"+id+"/", nil)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
	m := ldJSON.FindSubmatch(body)
	if m == nil {
		return nil, fmt.Errorf("no ld+json")
	}
	var ld struct {
		Description string          `json:"description"`
		Genre       json.RawMessage `json:"genre"`
		Duration    string          `json:"duration"`
		Rating      struct {
			V json.Number `json:"ratingValue"`
		} `json:"aggregateRating"`
	}
	if err := json.Unmarshal(m[1], &ld); err != nil {
		return nil, err
	}
	out := &Info{Plot: ld.Description}
	var gs []string
	if json.Unmarshal(ld.Genre, &gs) != nil {
		var g string
		if json.Unmarshal(ld.Genre, &g) == nil && g != "" {
			gs = []string{g}
		}
	}
	out.Genres = gs
	if dm := isoDur.FindStringSubmatch(ld.Duration); dm != nil {
		h, _ := strconv.Atoi(dm[1])
		mi, _ := strconv.Atoi(dm[2])
		if t := h*60 + mi; t > 0 {
			out.Runtime = fmt.Sprintf("%d min", t)
		}
	}
	if f, err := ld.Rating.V.Float64(); err == nil {
		out.Rating = round1(f)
	}
	return out, nil
}

// ── source 2: OMDb ─────────────────────────────────────────────────────────────
type omdbResp struct {
	Response, Title, Year, Poster, Genre, Plot, Runtime, ImdbRating, ImdbID string
}

func na(s string) string {
	if s == "N/A" {
		return ""
	}
	return s
}

func omdbInfo(d omdbResp, title, year string) *Info {
	full, thumb := imdbSizes(d.Poster)
	var genres []string
	for _, g := range strings.Split(na(d.Genre), ",") {
		if g = strings.TrimSpace(g); g != "" {
			genres = append(genres, g)
		}
	}
	r, _ := strconv.ParseFloat(d.ImdbRating, 64)
	y := firstNonEmpty(strings.Split(d.Year, "–")[0], year)
	return &Info{Poster: full, Thumb: thumb, Source: "omdb", Title: firstNonEmpty(d.Title, title), Year: y,
		Rating: round1(r), Genres: genres, Plot: na(d.Plot), Runtime: na(d.Runtime), IMDbID: d.ImdbID}
}

func omdb(ctx context.Context, params url.Values, title, year string) (*Info, error) {
	if config.C.OMDBKey == "" {
		return nil, nil
	}
	params.Set("apikey", config.C.OMDBKey)
	params.Set("plot", "short")
	var d omdbResp
	if err := getJSON(ctx, "https://www.omdbapi.com/?"+params.Encode(), &d); err != nil {
		return nil, err
	}
	if d.Response != "True" {
		return nil, nil
	}
	return omdbInfo(d, title, year), nil
}

func omdbByTitle(ctx context.Context, title, year, kind string) (*Info, error) {
	typ := "movie"
	if kind == "series" {
		typ = "series"
	}
	p := url.Values{"t": {title}, "type": {typ}}
	if year != "" {
		p.Set("y", year)
	}
	r, err := omdb(ctx, p, title, year)
	if r == nil && err == nil && year != "" { // filename year can be wrong
		p.Del("y")
		return omdb(ctx, p, title, year)
	}
	return r, err
}

// ── source 3: TMDB ─────────────────────────────────────────────────────────────
func tmdb(ctx context.Context, title, year, kind string) (*Info, error) {
	if config.C.TMDBKey == "" {
		return nil, nil
	}
	path, yk := "search/movie", "year"
	if kind == "series" {
		path, yk = "search/tv", "first_air_date_year"
	}
	p := url.Values{"api_key": {config.C.TMDBKey}, "query": {title}, "include_adult": {"false"}}
	if year != "" {
		p.Set(yk, year)
	}
	var r struct {
		Results []struct {
			Title, Name, ReleaseDate, FirstAirDate, PosterPath, Overview string
			VoteAverage                                                  float64 `json:"vote_average"`
		} `json:"results"`
	}
	if err := getJSON(ctx, "https://api.themoviedb.org/3/"+path+"?"+p.Encode(), &r); err != nil {
		return nil, err
	}
	var cs []cand
	for i, x := range r.Results {
		cs = append(cs, cand{firstNonEmpty(x.Title, x.Name), firstNonEmpty(x.ReleaseDate, x.FirstAirDate), i})
	}
	i := pick(cs, title, year)
	if i < 0 {
		return nil, nil
	}
	m := r.Results[i]
	info := &Info{Source: "tmdb", Title: firstNonEmpty(m.Title, m.Name, title), Rating: round1(m.VoteAverage), Plot: m.Overview}
	d := firstNonEmpty(m.ReleaseDate, m.FirstAirDate)
	if len(d) >= 4 {
		info.Year = d[:4]
	} else {
		info.Year = year
	}
	if m.PosterPath != "" {
		info.Poster = "https://image.tmdb.org/t/p/original" + m.PosterPath
		info.Thumb = "https://image.tmdb.org/t/p/w500" + m.PosterPath
	}
	return info, nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// merge: first result with a poster; fill text gaps from the rest.
func merge(found []*Info) *Info {
	if len(found) == 0 {
		return nil
	}
	base := *found[0]
	for _, f := range found {
		if f.Poster != "" {
			base = *f
			break
		}
	}
	for _, o := range found {
		base.Title = firstNonEmpty(base.Title, o.Title)
		base.Year = firstNonEmpty(base.Year, o.Year)
		base.Plot = firstNonEmpty(base.Plot, o.Plot)
		base.Runtime = firstNonEmpty(base.Runtime, o.Runtime)
		base.IMDbID = firstNonEmpty(base.IMDbID, o.IMDbID)
		if base.Rating == 0 {
			base.Rating = o.Rating
		}
		if len(base.Genres) == 0 {
			base.Genres = o.Genres
		}
	}
	return &base
}

func lookup(title, year, kind string) *Info {
	sem <- struct{}{}
	defer func() { <-sem }()
	var found []*Info
	steps := []struct {
		name string
		fn   func(context.Context) (*Info, error)
	}{
		{"imdb", func(c context.Context) (*Info, error) {
			r, err := imdbSearch(c, title, year, kind)
			if r == nil && err == nil && year != "" && kind != "series" {
				r, err = imdbSearch(c, title, "", kind)
			}
			return r, err
		}},
		{"omdb", func(c context.Context) (*Info, error) { return omdbByTitle(c, title, year, kind) }},
		{"tmdb", func(c context.Context) (*Info, error) { return tmdb(c, title, year, kind) }},
	}
	for _, s := range steps {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		r, _ := s.fn(ctx)
		cancel()
		if r != nil {
			found = append(found, r)
			if r.Poster != "" {
				break
			}
		}
	}
	return merge(found)
}

func empty(title, year string) Info { return Info{Title: title, Year: year, Genres: []string{}} }

func trim() {
	if len(cache) <= cacheMax {
		return
	}
	type kv struct {
		k string
		t time.Time
	}
	var all []kv
	for k, v := range cache {
		all = append(all, kv{k, v.exp})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
	for _, e := range all[:cacheMax/5] {
		delete(cache, e.k)
	}
}

func getCached(title, year, kind string) Info {
	ck := kind + "|" + names.Norm(title) + "|" + year
	mu.Lock()
	if h, ok := cache[ck]; ok && h.exp.After(time.Now()) {
		mu.Unlock()
		return h.info
	}
	c, running := inflight[ck]
	if !running {
		c = &call{done: make(chan struct{})}
		inflight[ck] = c
		go func() {
			r := lookup(title, year, kind)
			if r != nil {
				c.info = *r
			} else {
				c.info = empty(title, year)
				c.info.Source = "" // miss
			}
			mu.Lock()
			delete(inflight, ck)
			ttl := missTTL
			if c.info.Poster != "" {
				ttl = hitTTL
			}
			cache[ck] = cached{time.Now().Add(ttl), c.info}
			trim()
			mu.Unlock()
			close(c.done)
		}()
	}
	mu.Unlock()
	<-c.done
	return c.info
}

// Get: cached poster/info lookup. Never fails; misses return an info with only title/year.
// detail=true also fills plot/genres/runtime.
func Get(title, year, kind string, detail bool) Info {
	info := getCached(title, year, kind)
	if !detail || info.IMDbID == "" || (info.Plot != "" && len(info.Genres) > 0) {
		return info
	}
	dk := "detail|" + kind + "|" + names.Norm(title) + "|" + year
	mu.Lock()
	if h, ok := cache[dk]; ok && h.exp.After(time.Now()) {
		mu.Unlock()
		return h.info
	}
	mu.Unlock()
	full := enrich(info)
	mu.Lock()
	cache[dk] = cached{time.Now().Add(hitTTL), full}
	trim()
	mu.Unlock()
	return full
}

func enrich(info Info) Info {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	extra, _ := imdbDetails(ctx, info.IMDbID)
	if extra == nil || (extra.Plot == "" && len(extra.Genres) == 0) {
		if o, _ := omdb(ctx, url.Values{"i": {info.IMDbID}}, "", ""); o != nil {
			extra = o
		}
	}
	out := info
	if extra != nil {
		if out.Plot == "" {
			out.Plot = extra.Plot
		}
		if len(out.Genres) == 0 {
			out.Genres = extra.Genres
		}
		if out.Runtime == "" {
			out.Runtime = extra.Runtime
		}
		if out.Rating == 0 {
			out.Rating = extra.Rating
		}
	}
	return out
}

// Item is one (title, year, kind) lookup request.
type Item struct{ Title, Year, Kind string }

// GetMany resolves lookups concurrently within budget. Slow ones keep running (they fill the cache); their slot is nil.
func GetMany(items []Item, budget time.Duration) []*Info {
	out := make([]*Info, len(items))
	var wg sync.WaitGroup
	for i, it := range items {
		wg.Add(1)
		go func(i int, it Item) {
			defer wg.Done()
			r := Get(it.Title, it.Year, it.Kind, false)
			mu.Lock()
			out[i] = &r
			mu.Unlock()
		}(i, it)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(budget):
	}
	mu.Lock()
	defer mu.Unlock()
	res := make([]*Info, len(out))
	copy(res, out)
	return res
}

// ── bulk search + full details (for /imdb, /search and spell-check) ───────────

// Suggest returns up to 10 IMDb title matches (movies + series) for a text.
func Suggest(ctx context.Context, query string) ([]Info, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil
	}
	var first rune = '_'
	for _, r := range q {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			first = r
		}
		break
	}
	var s sugg
	u := fmt.Sprintf("https://v3.sg.media-imdb.com/suggestion/%c/%s.json", first, url.PathEscape(q))
	if err := getJSON(ctx, u, &s); err != nil {
		if r := omdbSearchList(ctx, query); len(r) > 0 {
			return r, nil
		}
		return nil, err
	}
	var out []Info
	for _, d := range s.D {
		if !strings.HasPrefix(d.ID, "tt") || d.L == "" {
			continue
		}
		y := ""
		if d.Y > 0 {
			y = strconv.Itoa(d.Y)
		}
		full, thumb := imdbSizes(d.I.URL)
		out = append(out, Info{Title: d.L, Year: y, IMDbID: d.ID, Poster: full, Thumb: thumb, Source: "imdb", Plot: d.Q})
		if len(out) >= 10 {
			break
		}
	}
	if len(out) == 0 {
		return omdbSearchList(ctx, query), nil
	}
	return out, nil
}

func omdbSearchList(ctx context.Context, query string) []Info {
	if config.C.OMDBKey == "" {
		return nil
	}
	var r struct {
		Response string
		Search   []struct{ Title, Year, ImdbID, Poster string }
	}
	if err := getJSON(ctx, "https://www.omdbapi.com/?"+url.Values{"apikey": {config.C.OMDBKey}, "s": {query}}.Encode(), &r); err != nil || r.Response != "True" {
		return nil
	}
	var out []Info
	for _, x := range r.Search {
		full, thumb := imdbSizes(x.Poster)
		out = append(out, Info{Title: x.Title, Year: x.Year, IMDbID: x.ImdbID, Poster: full, Thumb: thumb, Source: "omdb"})
	}
	return out
}

// Full is everything the IMDb card can show.
type Full struct {
	Info
	Kind     string
	URL      string
	Director string
	Cast     string
	Released string
	Rating18 string
}

var detailCache sync.Map // id -> detailEntry

type detailEntry struct {
	at time.Time
	f  *Full
}

// Details returns full info for one IMDb id (30 min cache, 3 tries, OMDb fallback).
func Details(ctx context.Context, imdbID string) (*Full, error) {
	imdbID = normID(imdbID)
	if imdbID == "" {
		return nil, fmt.Errorf("bad imdb id")
	}
	if v, ok := detailCache.Load(imdbID); ok {
		if e := v.(detailEntry); time.Since(e.at) < 30*time.Minute {
			return e.f, nil
		}
	}
	store := func(f *Full) (*Full, error) {
		detailCache.Store(imdbID, detailEntry{time.Now(), f})
		return f, nil
	}
	var lastErr error
	// 1) title page (best data, but IMDb often blocks datacenter IPs)
	for i := 0; i < 2; i++ {
		if i > 0 {
			time.Sleep(1200 * time.Millisecond)
		}
		c, cancel := context.WithTimeout(ctx, 12*time.Second)
		f, err := fullFromIMDb(c, imdbID)
		cancel()
		if err == nil && f != nil {
			return store(f)
		}
		lastErr = err
		if err != nil && strings.Contains(err.Error(), "http 403") {
			break // blocked, retrying the same page will not help
		}
	}
	log.Printf("imdb page failed for %s: %v (trying graphql)", imdbID, lastErr)
	// 2) IMDb GraphQL API
	{
		c, cancel := context.WithTimeout(ctx, 12*time.Second)
		f, err := fullFromGraphQL(c, imdbID)
		cancel()
		if err == nil && f != nil {
			return store(f)
		}
		if err != nil {
			lastErr = err
			log.Printf("imdb graphql failed for %s: %v", imdbID, err)
		}
	}
	// 3) TMDB (needs TMDB_API_KEY): find by imdb id, then full details + credits
	if config.C.TMDBKey != "" {
		c, cancel := context.WithTimeout(ctx, 12*time.Second)
		f, err := fullFromTMDB(c, imdbID)
		cancel()
		if err == nil && f != nil {
			return store(f)
		}
		if err != nil {
			lastErr = err
			log.Printf("tmdb details failed for %s: %v", imdbID, err)
		}
	}
	// 4) suggestion API: always reachable, gives title / year / poster / cast
	{
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		f, err := fullFromSuggest(c, imdbID)
		cancel()
		if err == nil && f != nil {
			return store(f)
		}
		if err != nil {
			lastErr = err
			log.Printf("imdb suggest failed for %s: %v", imdbID, err)
		}
	}
	return nil, lastErr
}

const gqlQuery = `query T($id: ID!) { title(id: $id) {
 titleText { text } originalTitleText { text } releaseYear { year }
 titleType { text } certificate { rating }
 ratingsSummary { aggregateRating }
 plot { plotText { plainText } }
 genres { genres { text } }
 runtime { seconds }
 primaryImage { url }
 releaseDate { day month year }
 directors: principalCredits(filter: {categories: ["director"]}) { credits { name { nameText { text } } } }
 cast: principalCredits(filter: {categories: ["actor", "actress"]}) { credits { name { nameText { text } } } }
} }`

func fullFromGraphQL(ctx context.Context, id string) (*Full, error) {
	vars, _ := json.Marshal(map[string]string{"id": id})
	u := "https://caching.graphql.imdb.com/?operationName=T&query=" + url.QueryEscape(gqlQuery) + "&variables=" + url.QueryEscape(string(vars))
	var r struct {
		Data struct {
			Title *struct {
				TitleText         struct{ Text string }
				OriginalTitleText struct{ Text string }
				ReleaseYear       struct{ Year int }
				TitleType         struct{ Text string }
				Certificate       struct{ Rating string }
				RatingsSummary    struct{ AggregateRating float64 }
				Plot              struct{ PlotText struct{ PlainText string } }
				Genres            struct{ Genres []struct{ Text string } }
				Runtime           struct{ Seconds int }
				PrimaryImage      struct{ URL string }
				ReleaseDate       struct{ Day, Month, Year int }
				Directors         []struct {
					Credits []struct {
						Name struct{ NameText struct{ Text string } }
					}
				}
				Cast []struct {
					Credits []struct {
						Name struct{ NameText struct{ Text string } }
					}
				}
			}
		}
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 3<<20)).Decode(&r); err != nil {
		return nil, err
	}
	t := r.Data.Title
	if t == nil || t.TitleText.Text == "" {
		return nil, fmt.Errorf("graphql: no title")
	}
	f := &Full{URL: "https://www.imdb.com/title/" + id + "/"}
	f.IMDbID, f.Source, f.Title, f.Plot = id, "imdb", t.TitleText.Text, t.Plot.PlotText.PlainText
	f.Poster, f.Thumb = imdbSizes(t.PrimaryImage.URL)
	f.Kind = "movie"
	if strings.Contains(strings.ToLower(t.TitleType.Text), "tv") {
		f.Kind = "tv series"
	}
	if t.ReleaseYear.Year > 0 {
		f.Year = strconv.Itoa(t.ReleaseYear.Year)
	}
	if d := t.ReleaseDate; d.Year > 0 {
		f.Released = fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
	}
	f.Rating18 = t.Certificate.Rating
	f.Rating = round1(t.RatingsSummary.AggregateRating)
	for _, g := range t.Genres.Genres {
		f.Genres = append(f.Genres, g.Text)
	}
	if t.Runtime.Seconds > 0 {
		f.Runtime = fmt.Sprintf("%d min", t.Runtime.Seconds/60)
	}
	names := func(in []struct {
		Credits []struct {
			Name struct{ NameText struct{ Text string } }
		}
	}) string {
		var out []string
		for _, g := range in {
			for _, c := range g.Credits {
				if n := c.Name.NameText.Text; n != "" && len(out) < 8 {
					out = append(out, n)
				}
			}
		}
		return strings.Join(out, ", ")
	}
	f.Director, f.Cast = names(t.Directors), names(t.Cast)
	return f, nil
}

func fullFromTMDB(ctx context.Context, id string) (*Full, error) {
	key := url.QueryEscape(config.C.TMDBKey)
	var fr struct {
		Movie []struct {
			ID int `json:"id"`
		} `json:"movie_results"`
		TV []struct {
			ID int `json:"id"`
		} `json:"tv_results"`
	}
	if err := getJSON(ctx, "https://api.themoviedb.org/3/find/"+id+"?external_source=imdb_id&api_key="+key, &fr); err != nil {
		return nil, err
	}
	kind, tid := "movie", 0
	switch {
	case len(fr.Movie) > 0:
		tid = fr.Movie[0].ID
	case len(fr.TV) > 0:
		kind, tid = "tv", fr.TV[0].ID
	default:
		return nil, fmt.Errorf("tmdb: id not found")
	}
	var d struct {
		Title       string  `json:"title"`
		Name        string  `json:"name"`
		Overview    string  `json:"overview"`
		PosterPath  string  `json:"poster_path"`
		ReleaseDate string  `json:"release_date"`
		FirstAir    string  `json:"first_air_date"`
		VoteAverage float64 `json:"vote_average"`
		Runtime     int     `json:"runtime"`
		EpisodeRun  []int   `json:"episode_run_time"`
		Genres      []struct {
			Name string `json:"name"`
		} `json:"genres"`
		Credits struct {
			Cast []struct {
				Name string `json:"name"`
			} `json:"cast"`
			Crew []struct {
				Name string `json:"name"`
				Job  string `json:"job"`
			} `json:"crew"`
		} `json:"credits"`
	}
	if err := getJSON(ctx, fmt.Sprintf("https://api.themoviedb.org/3/%s/%d?append_to_response=credits&api_key=%s", kind, tid, key), &d); err != nil {
		return nil, err
	}
	f := &Full{URL: "https://www.imdb.com/title/" + id + "/", Kind: "movie"}
	f.IMDbID, f.Source = id, "tmdb"
	f.Title, f.Plot, f.Rating = firstNonEmpty(d.Title, d.Name), d.Overview, round1(d.VoteAverage)
	if kind == "tv" {
		f.Kind = "tv series"
	}
	f.Released = firstNonEmpty(d.ReleaseDate, d.FirstAir)
	if len(f.Released) >= 4 {
		f.Year = f.Released[:4]
	}
	if d.PosterPath != "" {
		f.Poster = "https://image.tmdb.org/t/p/original" + d.PosterPath
		f.Thumb = "https://image.tmdb.org/t/p/w500" + d.PosterPath
	}
	for _, g := range d.Genres {
		f.Genres = append(f.Genres, g.Name)
	}
	rt := d.Runtime
	if rt == 0 && len(d.EpisodeRun) > 0 {
		rt = d.EpisodeRun[0]
	}
	if rt > 0 {
		f.Runtime = fmt.Sprintf("%d min", rt)
	}
	var cast, dirs []string
	for i, c := range d.Credits.Cast {
		if i < 8 {
			cast = append(cast, c.Name)
		}
	}
	for _, c := range d.Credits.Crew {
		if c.Job == "Director" {
			dirs = append(dirs, c.Name)
		}
	}
	f.Cast, f.Director = strings.Join(cast, ", "), strings.Join(dirs, ", ")
	if f.Title == "" {
		return nil, fmt.Errorf("tmdb: empty title")
	}
	return f, nil
}

// fullFromSuggest builds a basic result from the public suggestion endpoint.
func fullFromSuggest(ctx context.Context, id string) (*Full, error) {
	var r struct {
		D []struct {
			ID string `json:"id"`
			L  string `json:"l"`
			Q  string `json:"q"`
			S  string `json:"s"`
			Y  int    `json:"y"`
			I  struct {
				URL string `json:"imageUrl"`
			} `json:"i"`
		} `json:"d"`
	}
	if err := getJSON(ctx, "https://v3.sg.media-imdb.com/suggestion/t/"+id+".json", &r); err != nil {
		return nil, err
	}
	for _, d := range r.D {
		if d.ID != id || d.L == "" {
			continue
		}
		f := &Full{URL: "https://www.imdb.com/title/" + id + "/", Kind: "movie"}
		f.IMDbID, f.Source, f.Title, f.Cast = id, "imdb", d.L, d.S
		f.Poster, f.Thumb = imdbSizes(d.I.URL)
		if d.Y > 0 {
			f.Year = strconv.Itoa(d.Y)
		}
		if strings.Contains(strings.ToLower(d.Q), "tv") {
			f.Kind = "tv series"
		}
		return f, nil
	}
	return nil, fmt.Errorf("suggest: id not found")
}

var idRe = regexp.MustCompile(`^(?:tt)?(\d{1,10})$`)

func normID(v string) string {
	v = strings.TrimSpace(v)
	for _, p := range []string{"imdbio_", "omdb_"} {
		v = strings.TrimPrefix(v, p)
	}
	if m := idRe.FindStringSubmatch(v); m != nil {
		return "tt" + m[1]
	}
	return ""
}

func personNames(raw json.RawMessage) string {
	var many []struct{ Name string }
	if json.Unmarshal(raw, &many) != nil {
		var one struct{ Name string }
		if json.Unmarshal(raw, &one) == nil && one.Name != "" {
			return one.Name
		}
		return ""
	}
	var ns []string
	for _, p := range many {
		if p.Name != "" {
			ns = append(ns, p.Name)
		}
	}
	return strings.Join(ns, ", ")
}

func fullFromIMDb(ctx context.Context, id string) (*Full, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://www.imdb.com/title/"+id+"/", nil)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
	m := ldJSON.FindSubmatch(body)
	if m == nil {
		return nil, fmt.Errorf("no ld+json")
	}
	var ld struct {
		Type          string          `json:"@type"`
		Name          string          `json:"name"`
		Image         string          `json:"image"`
		Description   string          `json:"description"`
		DatePublished string          `json:"datePublished"`
		ContentRating string          `json:"contentRating"`
		Genre         json.RawMessage `json:"genre"`
		Director      json.RawMessage `json:"director"`
		Actor         json.RawMessage `json:"actor"`
		Duration      string          `json:"duration"`
		Rating        struct {
			V json.Number `json:"ratingValue"`
		} `json:"aggregateRating"`
	}
	if err := json.Unmarshal(m[1], &ld); err != nil {
		return nil, err
	}
	f := &Full{URL: "https://www.imdb.com/title/" + id + "/"}
	f.IMDbID, f.Source, f.Title, f.Plot = id, "imdb", html0(ld.Name), html0(ld.Description)
	f.Poster, f.Thumb = imdbSizes(ld.Image)
	f.Kind = "movie"
	if strings.Contains(ld.Type, "TV") {
		f.Kind = "tv series"
	}
	if len(ld.DatePublished) >= 4 {
		f.Year = ld.DatePublished[:4]
	}
	f.Released = ld.DatePublished
	f.Rating18 = ld.ContentRating
	if json.Unmarshal(ld.Genre, &f.Genres) != nil {
		var g string
		if json.Unmarshal(ld.Genre, &g) == nil && g != "" {
			f.Genres = []string{g}
		}
	}
	f.Director, f.Cast = personNames(ld.Director), personNames(ld.Actor)
	if dm := isoDur.FindStringSubmatch(ld.Duration); dm != nil {
		h, _ := strconv.Atoi(dm[1])
		mi, _ := strconv.Atoi(dm[2])
		if t := h*60 + mi; t > 0 {
			f.Runtime = fmt.Sprintf("%d min", t)
		}
	}
	if v, err := ld.Rating.V.Float64(); err == nil {
		f.Rating = round1(v)
	}
	if f.Title == "" {
		return nil, fmt.Errorf("empty title")
	}
	return f, nil
}

func html0(s string) string {
	return strings.NewReplacer("&apos;", "'", "&quot;", `"`, "&amp;", "&").Replace(s)
}
