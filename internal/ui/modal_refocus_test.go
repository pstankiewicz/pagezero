package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// A question that closes gives the keyboard back to the dialog under it,
// not to the editor behind it (audit 22 B22-B1).
func TestModalReturnsFocusToDialog(t *testing.T) {
	dialogs := []struct {
		name   string
		open   func(*state)
		isOpen func(*state) bool
	}{
		{"settings", func(s *state) { s.openSettings() }, func(s *state) bool { return s.setd.open }},
		{"tools", func(s *state) { s.openTools("") }, func(s *state) bool { return s.xt.open }},
		{"examples", func(s *state) { s.openExamples() }, func(s *state) bool { return s.exw.open }},
		{"newproject", func(s *state) { s.openNewProject() }, func(s *state) bool { return s.np.open }},
		{"routines", func(s *state) { s.openRoutines() }, func(s *state) bool { return s.rw.open }},
		{"tool", func(s *state) { s.openTool("table") }, func(s *state) bool { return s.td != nil }},
	}
	answers := []struct {
		name string
		keys []key.Name
	}{
		{"yes", []key.Name{key.NameReturn}},
		{"no", []key.Name{key.NameTab, key.NameReturn}},
		{"escape", []key.Name{key.NameEscape}},
	}
	for _, d := range dialogs {
		// One window per dialog: many windows in one test run weigh on the
		// soak tests' heap measurements.
		t.Run(d.name, func(t *testing.T) {
			root := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
			h := newHarnessOpts(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}, Path: filepath.Join(root, "src", "main.asm")})
			h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
			for _, a := range answers {
				d.open(h.s)
				for range 6 {
					h.frame()
				}
				if !d.isOpen(h.s) {
					t.Fatalf("%s: dialog did not open", a.name)
				}
				before := h.text()
				h.s.showModal("Q", "Question?",
					modalBtn{label: "Yes", def: true},
					modalBtn{label: "No", cancel: true})
				for range 3 {
					h.frame()
				}
				for _, k := range a.keys {
					h.press(k, 0)
				}
				if h.s.modal != nil {
					t.Fatalf("%s: question still open", a.name)
				}
				for range 6 {
					h.frame()
				}
				h.typeText("ZZ")
				if got := h.text(); got != before {
					t.Fatalf("%s: keys reached the editor: %q", a.name, got)
				}
				if !d.isOpen(h.s) {
					t.Fatalf("%s: dialog closed by the keys", a.name)
				}
				h.press(key.NameEscape, 0)
				if d.isOpen(h.s) && d.name == "settings" {
					h.press(key.NameEscape, 0) // the first one cleared the typed search
				}
				if d.isOpen(h.s) {
					t.Fatalf("%s: Escape did not reach the dialog", a.name)
				}
			}
		})
	}
}
