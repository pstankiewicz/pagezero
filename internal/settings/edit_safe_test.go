package settings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// R65E-B1: an edit of one key must never make a valid settings file
// unreadable. Each file below loads; after SetEditorMinimap(true) it must
// still load with minimap on, or the edit is refused with an *EditError and
// the file is unchanged.
func TestSetTableKeyKeepsValidFilesValid(t *testing.T) {
	cases := map[string]string{
		"bom":          "\ufeff[editor]\nminimap = false\n\n[ui]\ntheme = \"solarized-dark\"\n",
		"spaces":       "[ editor ]\nminimap = false\n",
		"spaces-tab":   "[\teditor ] # mine\nminimap = false\n",
		"quoted-table": "[\"editor\"]\nminimap = false\n",
		"single-quote": "['editor']\nminimap = false\n",
		"quoted-key":   "[editor]\n\"minimap\" = false\n",
		"dotted-root":  "editor.minimap = false\n\n[ui]\ntheme = \"solarized-dark\"\n",
		"dotted-other": "editor.vim = true\n\n[ui]\ntheme = \"solarized-dark\"\n",
		"dotted-quote": "\"editor\".'minimap' = false\n",
		"inline":       "editor = { minimap = false }\n",
		"inline-other": "editor = { vim = true }\n[ui]\ntheme = \"solarized-dark\"\n",
		"inline-empty": "editor = {}\n",
		"crlf":         "[ui]\r\ntheme = \"solarized-dark\"\r\n\r\n[editor]\r\nminimap = false\r\n",
		"crlf-new":     "[ui]\r\ntheme = \"solarized-dark\"\r\n",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.toml")
			if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := Load(path); err != nil {
				t.Fatalf("the input does not load: %v", err)
			}
			err := SetEditorMinimap(path, true)
			data, _ := os.ReadFile(path)
			if err != nil {
				var ee *EditError
				if !errors.As(err, &ee) {
					t.Fatalf("refused without an EditError: %v", err)
				}
				if string(data) != in {
					t.Fatalf("a refused edit changed the file:\n%q", data)
				}
				return
			}
			s, _, lerr := Load(path)
			if lerr != nil {
				t.Fatalf("the edit broke the file: %v\n%q", lerr, data)
			}
			if !s.Editor.Minimap {
				t.Fatalf("minimap not on:\n%q", data)
			}
			if strings.Contains(in, "solarized") && s.UI.Theme != "solarized-dark" {
				t.Fatalf("theme lost:\n%q", data)
			}
			if strings.Contains(in, "vim = true") && !s.Editor.Vim {
				t.Fatalf("vim lost:\n%q", data)
			}
			if strings.HasPrefix(in, "\ufeff") != strings.HasPrefix(string(data), "\ufeff") {
				t.Fatalf("BOM not kept:\n%q", data)
			}
			if strings.Contains(in, "\r\n") {
				if n := strings.Count(string(data), "\n"); n != strings.Count(string(data), "\r\n") {
					t.Fatalf("mixed line endings:\n%q", data)
				}
			}
		})
	}
}

// The simple forms are edited in place, not refused.
func TestSetTableKeyEditsSimpleFormsInPlace(t *testing.T) {
	for in, want := range map[string]string{
		"\ufeff[editor]\nminimap = false\n": "\ufeff[editor]\nminimap = true\n",
		"[ editor ]\nminimap = false\n":     "[ editor ]\nminimap = true\n",
		"[\"editor\"]\nminimap = false\n":   "[\"editor\"]\nminimap = true\n",
		"[editor]\n\"minimap\" = false\n":   "[editor]\nminimap = true\n",
		"editor.minimap = false\n":          "editor.minimap = true\n",
		"editor.vim = true\n[ui]\n":         "editor.vim = true\neditor.minimap = true\n[ui]\n",
		"editor = { minimap = false }\n":    "editor = { minimap = true }\n",
		"editor = { vim = true }\n":         "editor = { vim = true, minimap = true }\n",
		"editor = {}\n":                     "editor = { minimap = true }\n",
		"[editor]\r\nminimap = false\r\n":   "[editor]\r\nminimap = true\r\n",
		"[ui]\r\nlanguage = \"en\"\r\n":     "[ui]\r\nlanguage = \"en\"\r\n\r\n[editor]\r\nminimap = true\r\n",
		"[editor]\r\nvim = true\r\n":        "[editor]\r\nvim = true\r\nminimap = true\r\n",
	} {
		got, err := setTableKey(in, "editor", "minimap", "true")
		if err != nil || got != want {
			t.Errorf("setTableKey(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// A form that cannot be edited simply is refused with a clear error, and the
// file stays as it was.
func TestSetTableKeyRefusesComplexForms(t *testing.T) {
	for _, in := range []string{
		"editor = { minimap = false,\n vim = true }\n", // not TOML 1.0 anyway
		"editor = { vim = { x = 1 }, a = [1, {b = 2}] \n",
	} {
		_, err := setTableKey(in, "editor", "minimap", "true")
		var ee *EditError
		if !errors.As(err, &ee) || ee.Kind != EditNotSimple || ee.Key != "editor.minimap" {
			t.Errorf("setTableKey(%q) err = %v, want EditNotSimple", in, err)
		}
	}
}

// The general guard: an edit whose result does not load is never written,
// whatever the writer.
func TestEditSettingsTextRefusesABreakingEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	in := "[editor]\nminimap = false\n"
	if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
		t.Fatal(err)
	}
	err := editSettingsText(path, func(text string) (string, error) {
		return text + "[editor]\nvim = true\n", nil
	})
	var ee *EditError
	if !errors.As(err, &ee) || ee.Kind != EditWouldBreak || ee.Line == 0 {
		t.Fatalf("err = %#v, want EditWouldBreak with a line", err)
	}
	if data, _ := os.ReadFile(path); string(data) != in {
		t.Fatalf("file changed: %q", data)
	}
}

// A file that does not load is not written by an edit that leaves it broken
// (R65E-P1); an edit that repairs it is written.
func TestEditSettingsTextOnABrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	in := "[ui]\nlanguage = \"!!\"\n[editor]\nminimap = false\n"
	if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
		t.Fatal(err)
	}
	err := SetEditorMinimap(path, true)
	var ee *EditError
	if !errors.As(err, &ee) || ee.Kind != EditBroken {
		t.Fatalf("err = %v, want EditBroken", err)
	}
	if data, _ := os.ReadFile(path); string(data) != in {
		t.Fatalf("file changed: %q", data)
	}
	if err := SetUILanguage(path, "pl"); err != nil {
		t.Fatalf("a repairing edit was refused: %v", err)
	}
	if s, _, err := Load(path); err != nil || s.UI.Language != "pl" || s.Editor.Minimap {
		t.Fatalf("after repair: %+v %v", s.UI, err)
	}
}

// Trust refuses a broken file with the same typed error.
func TestTrustOnABrokenFileIsAnEditError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	in := "[editor\n"
	if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := AddTrustedFolder(path, t.TempDir())
	var ee *EditError
	if !errors.As(err, &ee) || ee.Kind != EditBroken || ee.Line == 0 {
		t.Fatalf("err = %#v, want EditBroken with a line", err)
	}
}

// R67A-R6: a comment after the value stays, and a new key goes after a
// multi-line array of a dotted root key.
func TestSetTableKeyKeepsCommentAndHandlesMultiLineDotted(t *testing.T) {
	for in, want := range map[string]string{
		"[editor]\nminimap = false # mine\n":         "[editor]\nminimap = true # mine\n",
		"[editor]\nminimap = false  # a \"#\" b\r\n": "[editor]\nminimap = true  # a \"#\" b\r\n",
		"editor.minimap = [\n 1,\n 2,\n] # c\n":      "editor.minimap = true # c\n",
		"editor.x = [\n 1,\n 2,\n]\n":                "editor.x = [\n 1,\n 2,\n]\neditor.minimap = true\n",
		"[editor]\nminimap = [\n 1 ] # c\r\n":        "[editor]\nminimap = true # c\r\n",
		"[editor]\nminimap = false\n":                "[editor]\nminimap = true\n",
	} {
		in = strings.ReplaceAll(in, "\r\n", "\n")
		want = strings.ReplaceAll(want, "\r\n", "\n")
		got, err := setTableKey(in, "editor", "minimap", "true")
		if err != nil || got != want {
			t.Errorf("setTableKey(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if got, _ := setTableKey("[editor]\r\nminimap = false # m\r\n", "editor", "minimap", "true"); got != "[editor]\r\nminimap = true # m\r\n" {
		t.Errorf("CRLF: %q", got)
	}
}
