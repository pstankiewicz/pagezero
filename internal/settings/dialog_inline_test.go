package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInlineValuesSetting(t *testing.T) {
	if !Default().Debug.InlineValues {
		t.Fatal("inline values are not on by default")
	}
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := SetDebugInlineValues(path, false); err != nil {
		t.Fatal(err)
	}
	set, _, err := Load(path)
	if err != nil || set.Debug.InlineValues {
		t.Fatalf("saved %v, %v", set.Debug.InlineValues, err)
	}
	if err := os.WriteFile(path, []byte("[debug]\nraise_on_stop = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if set, _, err = Load(path); err != nil || !set.Debug.InlineValues {
		t.Fatalf("a file without the key: %v, %v", set.Debug.InlineValues, err)
	}
}
