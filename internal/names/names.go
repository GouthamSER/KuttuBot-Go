// Package names turns release file names into titles/keys and recovers cut-off names from captions.
package names

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var (
	leadingTags = regexp.MustCompile(`(?i)^\s*(?:\[[^\]]*\]|\([^)]*\)|@\w+|www\.\S+?\.\w{2,4}\b)[\s._-]*`)
	yearRe      = regexp.MustCompile(`(?:19|20)\d{2}`)
	episodeRe   = regexp.MustCompile(`(?i)\b(?:S\d{1,2}[\s._-]*EP?(?:isode)?[\s._-]*\d{1,3}|S\d{1,2}\b|E\d{2,3}\b|Season[\s._-]*\d+|Ep(?:isode)?[\s._-]*\d+)`)
	junkRe      = regexp.MustCompile(`(?i)\b(?:480p|576p|720p|1080p|1440p|2160p|4k|uhd|hdr|web[\s-]?dl|webrip|web|hdrip|hdtv|bluray|brrip|bdrip|dvdrip|hdcam|camrip|cam|hdts|predvd|x264|x265|h\.?26[45]|hevc|10bit|aac|ac3|dd\+?\d?|ddp\d?|atmos|esubs?|msubs?|dual|multi|proper|uncut|extended|org|true|amzn|nf|hotstar|zee5|sonyliv)\b`)
	langRe      = regexp.MustCompile(`(?i)\b(?:hindi|tamil|telugu|malayalam|kannada|english|bengali|marathi|punjabi)\b`)
	trailLang   = regexp.MustCompile(`(?i)(?:\s+(?:hindi|tamil|telugu|malayalam|kannada|english|bengali|marathi|punjabi|urdu|dubbed|dub|hq|hd|clean|audio|line|tam|tel|hin|mal|kan|eng))+$`)

	reUnderscore = regexp.MustCompile(`[._+]+`)
	reDashSpace  = regexp.MustCompile(`\s+-\s+|\s*-\s*(?:\s|$)`)
	reSpaces     = regexp.MustCompile(`\s+`)
	reNonAlnum   = regexp.MustCompile(`[^a-z0-9]+`)
)

var VideoExts = []string{"mkv", "mp4", "avi", "mov", "m4v", "webm", "ts", "wmv", "flv", "mpg", "mpeg"}
var NonVideoExts = []string{"srt", "ass", "zip", "rar", "7z", "txt", "nfo", "mp3", "flac", "m4a", "wav", "ogg", "opus", "jpg", "jpeg", "png", "pdf", "apk"}
var extRe = regexp.MustCompile(`(?i)[\s._-]+(` + strings.Join(append(append([]string{}, VideoExts...), NonVideoExts...), "|") + `)$`)

type Parsed struct {
	Title, Year, Kind, Key, Ext string
	IsVideo                     bool
}

func stripLang(t string) string {
	out := trailLang.ReplaceAllString(t, "")
	if len(out) >= 2 {
		return out
	}
	return t
}

func clean(s string) string {
	s = reUnderscore.ReplaceAllString(s, " ")
	s = reDashSpace.ReplaceAllString(s, " ")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.Trim(strings.TrimSpace(s), " -[]()")
}

// Norm lowercases and drops everything but a-z0-9.
func Norm(s string) string { return reNonAlnum.ReplaceAllString(strings.ToLower(s), "") }

// years finds standalone 4-digit years (not part of a longer number).
func years(text string) [][]int {
	var out [][]int
	for _, m := range yearRe.FindAllStringIndex(text, -1) {
		if m[0] > 0 && text[m[0]-1] >= '0' && text[m[0]-1] <= '9' {
			continue
		}
		if m[1] < len(text) && text[m[1]] >= '0' && text[m[1]] <= '9' {
			continue
		}
		out = append(out, m)
	}
	return out
}

func isNonVideo(ext string) bool {
	for _, e := range NonVideoExts {
		if e == ext {
			return true
		}
	}
	return false
}

// Parse = best-effort movie/series title + year from a release file name.
func Parse(fileName string) Parsed {
	raw := strings.TrimSpace(fileName)
	ext := ""
	if em := extRe.FindStringSubmatchIndex(raw); em != nil {
		ext = strings.ToLower(raw[em[2]:em[3]])
		raw = raw[:em[0]]
	}
	for i := 0; i < 3; i++ {
		n := leadingTags.ReplaceAllString(raw, "")
		if n == raw {
			break
		}
		raw = n
	}
	text := reUnderscore.ReplaceAllString(raw, " ")

	ep := episodeRe.FindStringIndex(text)
	stop := len(text)
	if ep != nil {
		stop = ep[0]
	}
	ys := years(text[:stop])
	var ym []int
	if len(ys) > 0 {
		ym = ys[0]
	}
	if ym != nil && ym[0] == 0 && len(ys) > 1 {
		ym = ys[1]
	} else if ym != nil && ym[0] == 0 {
		ym = nil
	}

	var cuts []int
	if ep != nil {
		cuts = append(cuts, ep[0])
	}
	if ym != nil {
		cuts = append(cuts, ym[0])
	}
	if j := junkRe.FindStringIndex(text); j != nil {
		cuts = append(cuts, j[0])
	}
	if l := langRe.FindStringIndex(text); l != nil && ym == nil && ep == nil {
		cuts = append(cuts, l[0])
	}
	minOf := func(a []int) int {
		m := a[0]
		for _, v := range a[1:] {
			if v < m {
				m = v
			}
		}
		return m
	}
	title := clean(text)
	if len(cuts) > 0 {
		title = clean(text[:minOf(cuts)])
	}
	if len(title) < 2 {
		var soft []int
		if ep != nil {
			soft = append(soft, ep[0])
		}
		if ym != nil {
			soft = append(soft, ym[0])
		}
		if len(soft) > 0 {
			title = clean(text[:minOf(soft)])
		} else {
			title = clean(text)
		}
	}
	if title == "" {
		title = clean(raw)
		if title == "" {
			title = fileName
		}
	}
	title = stripLang(title)

	kind := "movie"
	if ep != nil {
		kind = "series"
	}
	year := ""
	if ym != nil && kind == "movie" {
		year = text[ym[0]:ym[1]]
	}
	norm := Norm(title)
	key := fmt.Sprintf("%s|%s", norm, year)
	if kind == "series" {
		key = norm
	}
	return Parsed{Title: title, Year: year, Kind: kind, Key: key, Ext: ext, IsVideo: !isNonVideo(ext)}
}

// ── full-name recovery ─────────────────────────────────────────────────────────
var (
	htmlBr  = regexp.MustCompile(`(?i)<\s*br\s*/?>`)
	htmlTag = regexp.MustCompile(`<[^>]+>`)
	nameExt = regexp.MustCompile(`[\s._-]([A-Za-z0-9]{2,5})$`)
)

// RecoverFullName returns the full file name found in the caption, or name unchanged.
func RecoverFullName(name, caption string) string {
	if name == "" || caption == "" {
		return name
	}
	m := nameExt.FindStringSubmatchIndex(name)
	if m == nil {
		return name
	}
	ext := strings.ToLower(name[m[2]:m[3]])
	base := Norm(name[:m[0]])
	if len(base) < 12 {
		return name
	}
	prefix := base
	if len(prefix) > 25 {
		prefix = prefix[:25]
	}
	text := html.UnescapeString(htmlTag.ReplaceAllString(htmlBr.ReplaceAllString(caption, "\n"), ""))
	for _, line := range strings.Split(text, "\n") {
		line = strings.Trim(strings.TrimSpace(line), "`\"'")
		if len(line) <= len(name) || !strings.HasSuffix(strings.ToLower(line), ext) {
			continue
		}
		ln := Norm(line)
		if strings.HasPrefix(ln, prefix) && strings.HasSuffix(ln, ext) && len(ln) > len(Norm(name)) {
			return line
		}
	}
	return name
}

// Size formats bytes like "1.46 GB".
func Size(size int64) string {
	units := []string{"Bytes", "KB", "MB", "GB", "TB", "PB", "EB"}
	f := float64(size)
	i := 0
	for f >= 1024.0 && i < len(units)-1 {
		i++
		f /= 1024.0
	}
	return fmt.Sprintf("%.2f %s", f, units[i])
}
