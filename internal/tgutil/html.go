package tgutil

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf16"
)

// Entity is one formatting span (offsets in UTF-16 units, as Telegram wants).
type Entity struct {
	Kind           string // bold italic underline strike code pre url texturl spoiler quote
	Offset, Length int
	URL            string
	Lang           string
}

var tagRe = regexp.MustCompile(`(?s)<(/?)([a-zA-Z-]+)((?:\s+[a-zA-Z-]+\s*=\s*(?:"[^"]*"|'[^']*'))*)\s*/?>`)
var attrRe = regexp.MustCompile(`([a-zA-Z-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)

func u16len(s string) int { return len(utf16.Encode([]rune(s))) }

type open struct {
	kind  string
	start int
	url   string
	lang  string
}

// ParseHTML converts Telegram-style HTML (b i u s em strong ins del code pre a blockquote tg-spoiler)
// into plain text + entities. Unknown tags are kept as text.
func ParseHTML(src string) (string, []Entity) {
	var out strings.Builder
	var ents []Entity
	var stack []open
	pos := 0
	curLen := 0
	write := func(s string) {
		s = html.UnescapeString(s)
		out.WriteString(s)
		curLen += u16len(s)
	}
	for _, m := range tagRe.FindAllStringSubmatchIndex(src, -1) {
		name := strings.ToLower(src[m[4]:m[5]])
		kind := ""
		switch name {
		case "b", "strong":
			kind = "bold"
		case "i", "em":
			kind = "italic"
		case "u", "ins":
			kind = "underline"
		case "s", "strike", "del":
			kind = "strike"
		case "code":
			kind = "code"
		case "pre":
			kind = "pre"
		case "a":
			kind = "texturl"
		case "blockquote":
			kind = "quote"
		case "tg-spoiler":
			kind = "spoiler"
		case "span":
			kind = "spoiler" // <span class="tg-spoiler">
		default:
			continue
		}
		write(src[pos:m[0]])
		pos = m[1]
		closing := src[m[2]:m[3]] == "/"
		if !closing {
			o := open{kind: kind, start: curLen}
			if m[6] >= 0 {
				for _, a := range attrRe.FindAllStringSubmatch(src[m[6]:m[7]], -1) {
					v := a[2]
					if v == "" {
						v = a[3]
					}
					if strings.EqualFold(a[1], "href") {
						o.url = html.UnescapeString(v)
					}
					if strings.EqualFold(a[1], "class") && strings.HasPrefix(v, "language-") {
						o.lang = strings.TrimPrefix(v, "language-")
					}
				}
			}
			stack = append(stack, o)
			continue
		}
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i].kind == kind {
				o := stack[i]
				stack = append(stack[:i], stack[i+1:]...)
				if curLen > o.start {
					e := Entity{Kind: o.kind, Offset: o.start, Length: curLen - o.start, URL: o.url, Lang: o.lang}
					if e.Kind == "texturl" && e.URL == "" {
						break
					}
					ents = append(ents, e)
				}
				break
			}
		}
	}
	write(src[pos:])
	return out.String(), ents
}

var mdLink = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)

// MarkdownLinksToHTML turns [text](url) into <a href> (some stored texts mix both).
func MarkdownLinksToHTML(s string) string {
	return mdLink.ReplaceAllString(s, `<a href="$2">$1</a>`)
}

// Escape escapes text for use inside HTML.
func Escape(s string) string { return html.EscapeString(s) }

// ToHTML renders text + entities back to Telegram HTML (used to store captions like Pyrogram's caption.html).
func ToHTML(text string, ents []Entity) string {
	if len(ents) == 0 {
		return html.EscapeString(text)
	}
	u := utf16.Encode([]rune(text))
	var evs []ev
	for i, e := range ents {
		evs = append(evs, ev{e.Offset, true, e, i}, ev{e.Offset + e.Length, false, e, i})
	}
	// stable order: by position; closings before openings; closings in reverse open order
	for i := 1; i < len(evs); i++ {
		for j := i; j > 0 && less(evs[j], evs[j-1]); j-- {
			evs[j], evs[j-1] = evs[j-1], evs[j]
		}
	}
	var b strings.Builder
	last := 0
	emit := func(to int) {
		if to > len(u) {
			to = len(u)
		}
		if to > last {
			b.WriteString(html.EscapeString(string(utf16.Decode(u[last:to]))))
			last = to
		}
	}
	for _, v := range evs {
		emit(v.pos)
		o, c := tags(v.e)
		if v.open {
			b.WriteString(o)
		} else {
			b.WriteString(c)
		}
	}
	emit(len(u))
	return b.String()
}

type ev struct {
	pos   int
	open  bool
	e     Entity
	order int
}

func less(a, b ev) bool {
	if a.pos != b.pos {
		return a.pos < b.pos
	}
	if a.open != b.open {
		return !a.open
	}
	if a.open {
		return a.e.Length > b.e.Length || (a.e.Length == b.e.Length && a.order > b.order)
	}
	if a.e.Offset != b.e.Offset {
		return a.e.Offset > b.e.Offset
	}
	return a.order < b.order
}

func tags(e Entity) (string, string) {
	switch e.Kind {
	case "bold":
		return "<b>", "</b>"
	case "italic":
		return "<i>", "</i>"
	case "underline":
		return "<u>", "</u>"
	case "strike":
		return "<s>", "</s>"
	case "code":
		return "<code>", "</code>"
	case "pre":
		return "<pre>", "</pre>"
	case "texturl":
		return `<a href="` + html.EscapeString(e.URL) + `">`, "</a>"
	case "quote":
		return "<blockquote>", "</blockquote>"
	case "spoiler":
		return "<tg-spoiler>", "</tg-spoiler>"
	}
	return "", ""
}
