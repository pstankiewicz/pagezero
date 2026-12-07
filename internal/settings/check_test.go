package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// Ported from test_no_check_when_switched_off (C64 Studio plugin, MIT): the
// check on save is on by default and a user turns it off.
func TestCheckOnSaveSetting(t *testing.T) {
	if !Default().LSP.CheckOnSave {
		t.Fatal("the check on save is off by default")
	}
	for _, c := range []struct {
		toml string
		want bool
	}{
		{"", true},
		{"[lsp]\nidle_seconds = 5\n", true},
		{"[lsp]\ncheck_on_save = false\n", false},
		{"[lsp]\ncheck_on_save = true\n", true},
	} {
		path := filepath.Join(t.TempDir(), "settings.toml")
		if err := os.WriteFile(path, []byte(c.toml), 0o644); err != nil {
			t.Fatal(err)
		}
		s, unknown, err := Load(path)
		if err != nil || len(unknown) != 0 {
			t.Fatalf("%q: %v %v", c.toml, err, unknown)
		}
		if s.LSP.CheckOnSave != c.want {
			t.Errorf("%q: check_on_save = %v", c.toml, s.LSP.CheckOnSave)
		}
	}
}
