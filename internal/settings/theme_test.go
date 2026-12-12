package settings

import (
	"os"
	"strings"
	"testing"
)

func TestSetUITheme(t *testing.T) {
	p := t.TempDir() + "/settings.toml"
	if err := os.WriteFile(p, []byte("# mine\n[ui]\nlanguage = \"pl\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetUITheme(p, "nord"); err != nil {
		t.Fatal(err)
	}
	if err := SetUITheme(p, "solarized-light"); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil || s.UI.Theme != "solarized-light" || s.UI.Language != "pl" {
		t.Fatalf("got %+v, %v", s.UI, err)
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), "# mine\n") || strings.Count(string(b), "theme =") != 1 {
		t.Fatalf("the file was rewritten:\n%s", b)
	}
	for _, bad := range []string{"Nord", "a b", "x\"y", strings.Repeat("a", MaxThemeIDLength+1)} {
		if err := SetUITheme(p, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// An ID no theme has (a file from a newer version) still loads; the
// window falls back to the default theme.
func TestUnknownThemeLoads(t *testing.T) {
	p := t.TempDir() + "/settings.toml"
	if err := os.WriteFile(p, []byte("[ui]\ntheme = \"some-future-theme\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil || s.UI.Theme != "some-future-theme" {
		t.Fatalf("got %+v, %v", s.UI, err)
	}
}
