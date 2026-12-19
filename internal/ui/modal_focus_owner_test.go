package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// A question that closes gives the keyboard back to the exact field that
// held it, whichever place that was (audit 23 B23-P1).
func TestModalReturnsFocusToTheField(t *testing.T) {
	places := []struct {
		name string
		open func(*harness)
		text func(*harness) string
	}{
		{"find", func(h *harness) { h.s.openFind(false, false) }, func(h *harness) string { return h.s.fb.find.Text() }},
		{"replace", func(h *harness) { h.s.openFind(true, true); h.s.fb.focusRep = true }, func(h *harness) string { return h.s.fb.rep.Text() }},
		{"encyclopedia", func(h *harness) { h.s.openEncyclopedia("") }, func(h *harness) string { return h.s.enc.search.Text() }},
	}
	answers := []struct {
		name string
		keys []key.Name
	}{
		{"yes", []key.Name{key.NameReturn}},
		{"no", []key.Name{key.NameTab, key.NameReturn}},
		{"escape", []key.Name{key.NameEscape}},
	}
	for _, p := range places {
		t.Run(p.name, func(t *testing.T) {
			root := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
			h := newHarnessOpts(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}, Path: filepath.Join(root, "src", "main.asm")})
			h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
			for _, a := range answers {
				p.open(h)
				for range 6 {
					h.frame()
				}
				before, field := h.text(), p.text(h)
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
				h.typeText("Q")
				if got := h.text(); got != before {
					t.Fatalf("%s: keys reached the editor: %q", a.name, got)
				}
				if got := p.text(h); strings.Count(got, "Q") != strings.Count(field, "Q")+1 {
					t.Fatalf("%s: field %q, want one more Q than %q", a.name, got, field)
				}
			}
		})
	}
}

func TestModalReturnsFocusToTheCommitField(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	gp := &h.s.gp
	gp.commitFocus = true
	for range 6 {
		h.frame()
	}
	before := h.text()
	h.s.showModal("Q", "Question?", modalBtn{label: "Yes", def: true}, modalBtn{label: "No", cancel: true})
	for range 3 {
		h.frame()
	}
	h.press(key.NameEscape, 0)
	for range 6 {
		h.frame()
	}
	h.typeText("Q")
	if got := gp.msg.Text(); got != "Q" {
		t.Fatalf("commit message %q", got)
	}
	if h.text() != before {
		t.Fatal("keys reached the editor")
	}
}
