package bot

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/GouthamSER/KuttuBot-Go/internal/db"
	"github.com/GouthamSER/KuttuBot-Go/internal/poster"
	"github.com/GouthamSER/KuttuBot-Go/internal/state"
)

var (
	slugBad  = regexp.MustCompile(`[^a-z0-9]+`)
	langSep  = regexp.MustCompile(`[._\-\[\]()+,]+`)
	langWord = regexp.MustCompile(`(?i)\b(hindi|tamil|telugu|malayalam|kannada|english|bengali|marathi|punjabi|hin|tam|tel|mal|kan|eng|ben|mar|pun)\b`)
	langName = map[string]string{
		"hindi": "Hindi", "hin": "Hindi", "tamil": "Tamil", "tam": "Tamil", "telugu": "Telugu", "tel": "Telugu",
		"malayalam": "Malayalam", "mal": "Malayalam", "kannada": "Kannada", "kan": "Kannada",
		"english": "English", "eng": "English", "bengali": "Bengali", "ben": "Bengali",
		"marathi": "Marathi", "mar": "Marathi", "punjabi": "Punjabi", "pun": "Punjabi",
	}
	hashBad = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// deepSlug turns a movie name into a safe /start payload part (a-z0-9 and "-", max 50 chars).
func deepSlug(s string) string {
	s = strings.Trim(slugBad.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 50 {
		s = strings.Trim(s[:50], "-")
	}
	return s
}

// audioFrom lists the audio languages found in the file names of a search result.
func audioFrom(files []db.Media) string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		for _, w := range langWord.FindAllString(langSep.ReplaceAllString(f.FileName, " "), -1) {
			n := langName[strings.ToLower(w)]
			if n != "" && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if len(out) == 0 {
		return "N/A"
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return strings.Join(out, ", ")
}

func hashtags(g []string) string {
	var out []string
	for _, x := range g {
		if t := hashBad.ReplaceAllString(x, ""); t != "" {
			out = append(out, "#"+t)
		}
	}
	if len(out) == 0 {
		return "N/A"
	}
	return strings.Join(out, " ")
}

// linkCaption builds the channel post: title, audio, rating, genres, director, cast, story.
func linkCaption(f *poster.Full, fallbackTitle, audio string) string {
	title, year, kind := fallbackTitle, "", "#MOVIE"
	var rating, genres, director, cast, plot = "N/A", "N/A", "N/A", "N/A", ""
	if f != nil {
		title, year = f.Title, f.Year
		if strings.Contains(strings.ToLower(f.Kind), "series") || strings.Contains(strings.ToLower(f.Kind), "tv") {
			kind = "#SERIES"
		}
		if f.Rating > 0 {
			rating = fmt.Sprintf("%.1f/10", f.Rating)
		}
		genres, director, cast, plot = hashtags(f.Genres), orNA(f.Director), orNA(f.Cast), f.Plot
	}
	head := "✅ <b>" + escape(strings.TrimSpace(title))
	if year != "" {
		head += " (" + escape(year) + ")"
	}
	head += "</b> " + kind
	cap := head + "\n\n<blockquote>🎙 <b>Audio:</b> " + escape(audio) + "</blockquote>\n\n" +
		"🌟 <b>Rating:</b> <code>" + escape(rating) + "</code>\n" +
		"🎭 <b>Genres:</b> " + escape(genres) + "\n" +
		"🎥 <b>Directors:</b> <code>" + escape(director) + "</code>\n" +
		"👥 <b>Cast:</b> <code>" + escape(cast) + "</code>"
	if plot = strings.TrimSpace(plot); plot != "" {
		room := 1000 - len([]rune(stripHTML(cap))) - 20 // 1024 caption limit
		if room > 60 {
			r := []rune(plot)
			if len(r) > room {
				plot = string(r[:room-1]) + "…"
			}
			cap += "\n\n<blockquote>📜 <b>Story:</b> " + escape(plot) + "</blockquote>"
		}
	}
	return cap
}

// cmdLink: /link <movie name>  ->  ready-to-post card with Trailer / More Info / Click Here to Download.
func (a *App) cmdLink(m *Msg, args string) {
	args = strings.TrimSpace(args)
	if args == "" {
		a.reply(m, "<b>❗ No Movie Name Provided!</b>\n\n<blockquote>📌 <b>Usage:</b>  <code>/link &lt;movie name&gt;</code>\n\n📎 <b>Example:</b>\n   <code>/link hail mary</code>\n   <code>/link kgf chapter 2 2022</code></blockquote>")
		return
	}
	slug := deepSlug(args)
	if slug == "" {
		a.reply(m, "❌ Use letters or numbers in the movie name.")
		return
	}
	wait, _ := a.T.Send(m.ChatID, "<b>⏳ Building post...</b>", nil, SendOpts{ReplyTo: m.ID})
	ctx, cancel := context.WithTimeout(a.ctx(), 30*time.Second)
	defer cancel()

	files, _, total, _ := db.Search(ctx, strings.ToLower(args), "", 10, 0)
	audio := audioFrom(files)
	name := ""
	if len(files) > 0 {
		name = files[0].FileName
	}
	info := a.imdbFor(strings.ToLower(args), name)

	link := "https://t.me/" + state.UName + "?start=getfile-" + slug
	title := titleCase(args)
	year := ""
	imdbURL := ""
	posterURL, thumb := "", ""
	if info != nil {
		title, year, imdbURL, posterURL, thumb = info.Title, info.Year, info.URL, info.Poster, info.Thumb
	}
	q := strings.TrimSpace(title + " " + year + " official trailer")
	kb := Keyboard{Row(URL("▶️ Trailer", "https://www.youtube.com/results?search_query="+url.QueryEscape(q)))}
	if imdbURL != "" {
		kb[0] = append(kb[0], URL("ℹ️ More Info", imdbURL))
	}
	kb = append(kb, Row(URL("📥 Click Here to Download 📥", link)))

	cap := linkCaption(info, title, audio)
	sent := false
	for _, p := range []string{posterURL, thumb} {
		if p == "" {
			continue
		}
		if _, err := a.T.SendPhoto(m.ChatID, p, cap, kb, SendOpts{}); err == nil {
			sent = true
			break
		}
	}
	if !sent {
		_, _ = a.T.Send(m.ChatID, cap, kb, SendOpts{NoPreview: true})
	}
	if wait != 0 {
		_ = a.T.Delete(m.ChatID, wait)
	}

	note := fmt.Sprintf("<b>🔗 Download link</b>\n<code>%s</code>", link)
	if total == 0 {
		note += "\n\n⚠️ <b>No files found</b> for this name yet. The link will show \"not found\" until you index it."
	} else {
		note += fmt.Sprintf("\n\n📁 <b>%d</b> file(s) match.", total)
	}
	_, _ = a.T.Send(m.ChatID, note, Keyboard{Row(URL("📤 Share This Link", "https://telegram.me/share/url?url="+url.QueryEscape(link)))},
		SendOpts{ReplyTo: m.ID, NoPreview: true})
}

func titleCase(s string) string {
	w := strings.Fields(s)
	for i := range w {
		r := []rune(w[i])
		if len(r) > 0 {
			w[i] = strings.ToUpper(string(r[:1])) + string(r[1:])
		}
	}
	return strings.Join(w, " ")
}
