package tutorial

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// TestPolishTutorialsNameNoEnglishMenus keeps menu paths such as "Build >
// Build" out of the Polish tutorials: the real menus are Polish there.
func TestPolishTutorialsNameNoEnglishMenus(t *testing.T) {
	files, err := filepath.Glob("data/*.pl.toml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no pl tutorials: %v", err)
	}
	menus := []string{"File", "Edit", "Selection", "View", "Go", "Build", "Debug", "Tools", "Music", "Help", "SID"}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, m := range menus {
			needle := m + " > "
			for from := 0; ; {
				i := strings.Index(s[from:], needle)
				if i < 0 {
					break
				}
				i += from
				from = i + len(needle)
				if i > 0 && unicode.IsLetter(rune(s[i-1])) {
					continue
				}
				t.Errorf("%s names the English menu %q", f, needle)
			}
		}
	}
}
