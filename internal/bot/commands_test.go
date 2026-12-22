package bot

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// aliases handled in router.go that intentionally have no menu entry.
var menuAliases = map[string]bool{"search": true, "mi": true, "req": true, "add": true, "viewfilters": true}

func TestCommandTableMatchesRouter(t *testing.T) {
	src, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	i := strings.Index(s, "func (a *App) command(")
	if i < 0 {
		t.Fatal("command() not found")
	}
	body := s[i:]
	if j := strings.Index(body, "\n// OnCallback"); j > 0 {
		body = body[:j]
	}
	inTable := map[string]bool{}
	for _, c := range commandTable {
		inTable[c.Name] = true
		if len(c.Name) > 32 || len(c.Desc) < 3 || len(c.Desc) > 256 || c.Name != strings.ToLower(c.Name) {
			t.Errorf("bad menu entry %q", c.Name)
		}
	}
	re := regexp.MustCompile(`case ((?:"[a-z_]+"(?:,\s*)?)+):`)
	name := regexp.MustCompile(`"([a-z_]+)"`)
	handled := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		for _, n := range name.FindAllStringSubmatch(m[1], -1) {
			handled[n[1]] = true
			if !inTable[n[1]] && !menuAliases[n[1]] {
				t.Errorf("command %q is handled in router.go but missing from commandTable", n[1])
			}
		}
	}
	for n := range inTable {
		if !handled[n] {
			t.Errorf("commandTable lists %q but router.go does not handle it", n)
		}
	}
}
