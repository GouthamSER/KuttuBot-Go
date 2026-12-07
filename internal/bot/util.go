package bot

import (
	"fmt"

	"github.com/GouthamSER/KuttuBot-Go/internal/tgutil"
)

func tgutilParse(s string) (string, []tgutil.Entity) { return tgutil.ParseHTML(s) }

func scanInt[T int | int64](s string, out *T) { _, _ = fmt.Sscan(s, out) }

// stripTags removes HTML tags (for alert popups, which are plain text).
func stripTags(s string) (string, []tgEnt) {
	t, _ := tgutilParse(s)
	return t, nil
}

type tgEnt struct{}

// parsePyList reads a Python list-of-strings repr: ['a', "b"] (used for stored alert texts).
func parsePyList(s string) []string {
	var out []string
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		q := rs[i]
		if q != '\'' && q != '"' {
			continue
		}
		var b []rune
		i++
		for ; i < len(rs) && rs[i] != q; i++ {
			if rs[i] == '\\' && i+1 < len(rs) {
				i++
				switch rs[i] {
				case 'n':
					b = append(b, '\n')
				case 't':
					b = append(b, '\t')
				default:
					b = append(b, rs[i])
				}
				continue
			}
			b = append(b, rs[i])
		}
		out = append(out, string(b))
	}
	return out
}
