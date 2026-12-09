package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/ide"
)

// Text files wrap by default and code does not; Word Wrap toggles the
// focused tab only, the menu shows its state, a split copies it, and the
// [editor] word_wrap setting changes the default.
func TestWordWrapPerTab(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	s.openPath(filepath.Join(root, "src", "main.asm"))
	h.frame()
	asm := s.fgroup().cur()
	if asm.ed.Wrap() {
		t.Fatal("assembly wraps by default")
	}
	s.openPath(filepath.Join(root, "readme.txt"))
	h.frame()
	txt := s.fgroup().cur()
	if txt == asm || !txt.ed.Wrap() {
		t.Fatal("a text file does not wrap by default")
	}
	if !s.itemChecked(menuItem{cmd: ide.CmdViewWordWrap}) {
		t.Fatal("the menu does not show the text tab's wrap")
	}
	h.pressCmd(ide.CmdViewWordWrap)
	if txt.ed.Wrap() || asm.ed.Wrap() {
		t.Fatal("the key did not turn wrap off in the text tab only")
	}
	if s.itemChecked(menuItem{cmd: ide.CmdViewWordWrap}) {
		t.Fatal("the menu still shows wrap on")
	}
	h.pressCmd(ide.CmdViewWordWrap)
	if !txt.ed.Wrap() {
		t.Fatal("the key did not turn wrap on again")
	}
	// A split shows the document wrapped like the view it came from.
	if !s.splitFocused(true) {
		t.Fatal("no split")
	}
	h.frame()
	if nt := s.fgroup().cur(); nt == nil || nt.ed == txt.ed || !nt.ed.Wrap() {
		t.Fatal("the split view does not wrap")
	}

	for _, tc := range []struct {
		setting  string
		text, ok bool
	}{{"", true, false}, {"text", true, false}, {"on", true, true}, {"off", false, false}, {" OFF ", false, false}} {
		s.look.wordWrap = tc.setting
		if s.wrapDefault("text") != tc.text || s.wrapDefault("asm") != tc.ok {
			t.Errorf("word_wrap %q: text %v asm %v", tc.setting, s.wrapDefault("text"), s.wrapDefault("asm"))
		}
	}
}
