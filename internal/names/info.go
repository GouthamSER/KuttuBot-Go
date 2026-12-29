package names

import (
	"regexp"
	"strings"
)

// FileInfo is what users want to see at a glance, read from the file name (and caption as a fallback).
type FileInfo struct {
	Quality, Lang, Sub string
}

var (
	infoSep    = regexp.MustCompile(`[._\-\[\]()+,|/]+`)
	reRes      = regexp.MustCompile(`(?i)\b(2160p|4k|uhd|1440p|1080p|720p|576p|540p|480p|360p|240p)\b`)
	reSource   = regexp.MustCompile(`(?i)\b(blu ?ray|bdrip|brrip|web ?dl|web ?rip|hdrip|hdtv|dvd ?rip|dvd ?scr|pre ?dvd|hdts|hd ?cam|cam ?rip|hdcam|tele ?sync|predvd|ds ?np|amzn|nf|hotstar|zee5|sonyliv)\b`)
	reSubEng   = regexp.MustCompile(`(?i)\b(e ?subs?|eng(lish)? ?subs?(titles?)?)\b`)
	reSubMulti = regexp.MustCompile(`(?i)\b(m ?subs?|multi ?subs?(titles?)?)\b`)
	reSubLang  = regexp.MustCompile(`(?i)\b(hindi|tamil|telugu|malayalam|kannada|bengali|arabic|spanish|french|german|indonesian|portuguese|russian) ?subs?(titles?)?\b`)
	reSubAny   = regexp.MustCompile(`(?i)\b(subs?|subbed|subtitles?|hc|hardsubs?)\b`)
	reLang     = regexp.MustCompile(`(?i)\b(hindi|tamil|telugu|malayalam|kannada|english|bengali|marathi|punjabi|gujarati|bhojpuri|urdu|korean|japanese|chinese|mandarin|spanish|french|german|russian|arabic|thai|hin|tam|tel|mal|kan|eng|kor|jap|chi)\b`)
	reDual     = regexp.MustCompile(`(?i)\b(dual|multi) ?audio\b`)
	langFull   = map[string]string{
		"hin": "Hindi", "tam": "Tamil", "tel": "Telugu", "mal": "Malayalam", "kan": "Kannada", "eng": "English",
		"kor": "Korean", "jap": "Japanese", "chi": "Chinese",
	}
)

func titleWord(s string) string {
	s = strings.ToLower(s)
	if f, ok := langFull[s]; ok {
		return f
	}
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func quality(s string) string {
	var parts []string
	if m := reRes.FindString(s); m != "" {
		m = strings.ToLower(m)
		if m == "4k" || m == "uhd" {
			m = strings.ToUpper(m)
		}
		parts = append(parts, m)
	}
	if m := reSource.FindString(s); m != "" {
		low := strings.ToLower(strings.ReplaceAll(m, " ", ""))
		nice := map[string]string{
			"bluray": "BluRay", "bdrip": "BDRip", "brrip": "BRRip", "webdl": "WEB-DL", "webrip": "WEBRip", "hdrip": "HDRip",
			"hdtv": "HDTV", "dvdrip": "DVDRip", "dvdscr": "DVDScr", "predvd": "PreDVD", "hdts": "HDTS", "hdcam": "HDCAM",
			"camrip": "CAMRip", "telesync": "TeleSync", "dsnp": "Disney+", "amzn": "Amazon", "nf": "Netflix",
			"hotstar": "Hotstar", "zee5": "ZEE5", "sonyliv": "SonyLIV",
		}
		if n, ok := nice[low]; ok {
			low = n
		}
		parts = append(parts, low)
	}
	if len(parts) == 0 {
		return "N/A"
	}
	return strings.Join(parts, " ")
}

// scan returns (quality, lang, sub) found in one text.
func scan(text string) (q, lang, sub string) {
	s := strings.Join(strings.Fields(infoSep.ReplaceAllString(text, " ")), " ")
	q = quality(s)
	switch {
	case reSubMulti.MatchString(s):
		sub = "Multi"
	case reSubLang.MatchString(s):
		sub = titleWord(reSubLang.FindStringSubmatch(s)[1])
	case reSubEng.MatchString(s):
		sub = "English"
	case reSubAny.MatchString(s):
		sub = "Yes"
	}
	// remove subtitle phrases so "Eng Sub" is not counted as English audio
	s = reSubMulti.ReplaceAllString(s, " ")
	s = reSubLang.ReplaceAllString(s, " ")
	s = reSubEng.ReplaceAllString(s, " ")
	seen := map[string]bool{}
	var ls []string
	for _, w := range reLang.FindAllString(s, -1) {
		n := titleWord(w)
		if !seen[n] {
			seen[n] = true
			ls = append(ls, n)
		}
	}
	if len(ls) > 6 {
		ls = ls[:6]
	}
	lang = strings.Join(ls, ", ")
	if lang == "" && reDual.MatchString(s) {
		lang = "Dual Audio"
	}
	return
}

// Info reads quality / audio languages / subtitles from the file name, using the caption only for what the name lacks.
func Info(fileName, caption string) FileInfo {
	q, l, s := scan(fileName)
	if q == "N/A" || l == "" || s == "" {
		cq, cl, cs := scan(caption)
		if q == "N/A" {
			q = cq
		}
		if l == "" {
			l = cl
		}
		if s == "" {
			s = cs
		}
	}
	if l == "" {
		l = "N/A"
	}
	if s == "" {
		s = "N/A"
	}
	return FileInfo{Quality: q, Lang: l, Sub: s}
}
