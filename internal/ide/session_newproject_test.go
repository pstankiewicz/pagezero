package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A session file from before the New Project fields loads with them empty;
// bad values are dropped.
func TestSessionNewProjectFields(t *testing.T) {
	dir := t.TempDir()
	load := func(js string) *SavedSession {
		t.Helper()
		p := filepath.Join(dir, "session.json")
		if err := os.WriteFile(p, []byte(js), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := LoadSession(p)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	old := load(`{"version":1,"recent_folders":[]}`)
	if old.NewProjectTemplate != "" || old.NewProjectParent != "" {
		t.Fatalf("old session: %q %q", old.NewProjectTemplate, old.NewProjectParent)
	}
	good := filepath.Join(dir, "PageZero Projects")
	js := `{"version":1,"new_project_template":"asm-irq","new_project_parent":` + quoteJSON(good) + `}`
	if s := load(js); s.NewProjectTemplate != "asm-irq" || s.NewProjectParent != good {
		t.Fatalf("kept: %q %q", s.NewProjectTemplate, s.NewProjectParent)
	}
	bad := load(`{"version":1,"new_project_template":"` + strings.Repeat("x", 100) + `","new_project_parent":"../rel"}`)
	if bad.NewProjectTemplate != "" || bad.NewProjectParent != "" {
		t.Fatalf("bad values kept: %q %q", bad.NewProjectTemplate, bad.NewProjectParent)
	}
}

func quoteJSON(s string) string {
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}
