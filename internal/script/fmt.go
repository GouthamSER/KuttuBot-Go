package script

import (
	"fmt"
	"strings"
)

// Fmt fills "{}" placeholders in order (Python str.format with positional {}).
func Fmt(tpl string, args ...any) string {
	for _, a := range args {
		i := strings.Index(tpl, "{}")
		if i < 0 {
			break
		}
		tpl = tpl[:i] + fmt.Sprint(a) + tpl[i+2:]
	}
	return tpl
}

// Named fills {name} placeholders from a map (CUSTOM_FILE_CAPTION, IMDB_TEMPLATE, BATCH_FILE_CAPTION).
// Unknown placeholders stay as they are.
func Named(tpl string, vals map[string]string) string {
	var b strings.Builder
	for i := 0; i < len(tpl); {
		if tpl[i] == '{' {
			if j := strings.IndexByte(tpl[i:], '}'); j > 0 {
				k := tpl[i+1 : i+j]
				if v, ok := vals[k]; ok {
					b.WriteString(v)
					i += j + 1
					continue
				}
			}
		}
		b.WriteByte(tpl[i])
		i++
	}
	return b.String()
}
