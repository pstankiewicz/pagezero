package i18n

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// TestMenuPathsNameRealMenus checks that every "Menu > Item" path quoted in a
// message starts with a top-level menu title of the same locale, so the
// Polish text never sends a user to "Build" when the menu is "Budowanie".
func TestMenuPathsNameRealMenus(t *testing.T) {
	for _, loc := range []string{"en", "pl"} {
		b, err := os.ReadFile(filepath.Join("locales", loc+".toml"))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(b), "\n")
		tops := map[string]bool{}
		for _, id := range []string{"menu_file", "menu_edit", "menu_selection", "menu_view", "menu_go", "menu_build", "menu_debug", "menu_tools", "menu_help"} {
			found := false
			for _, l := range lines {
				if k, v, ok := strings.Cut(l, " = "); ok && k == id {
					tops[strings.Trim(v, "\" \r")] = true
					found = true
				}
			}
			if !found {
				t.Fatalf("%s.toml: no %s", loc, id)
			}
		}
		for n, l := range lines {
			_, v, ok := strings.Cut(l, " = ")
			if !ok {
				continue
			}
			prev := -1 // end of the previous arrow of the same path
			for off := 0; ; {
				i := strings.Index(v[off:], " > ")
				if i < 0 {
					break
				}
				i += off
				off = i + 3
				if prev >= 0 && !strings.ContainsAny(v[prev:i], ".,;:()\"") && len(strings.Fields(v[prev:i])) <= 4 {
					prev = off
					continue // a later step of the same path
				}
				prev = off
				// the word before the arrow, and what precedes it
				start := strings.LastIndexAny(v[:i], " (\"") + 1
				word := v[start:i]
				if word == "" {
					continue
				}
				if r, _ := utf8.DecodeRuneInString(word); !unicode.IsUpper(r) {
					continue // not a menu path ("# z > starszy")
				}
				if !tops[word] {
					t.Errorf("%s.toml:%d: %q is not a top-level menu title: %s", loc, n+1, word, strings.TrimSpace(l))
				}
			}
		}
	}
}
