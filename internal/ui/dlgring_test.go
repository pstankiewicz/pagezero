package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func ringHarness(t *testing.T) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	h := newHarnessOpts(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}, Path: filepath.Join(root, "src", "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	return h
}

func (h *harness) tab(n int, mods key.Modifiers) {
	h.t.Helper()
	for range n {
		h.press(key.NameTab, mods)
	}
	for range 3 {
		h.frame()
	}
}

// Tab reaches the buttons of Examples and Enter presses them.
func TestExamplesRingReachesButtons(t *testing.T) {
	h := ringHarness(t)
	s := h.s
	s.openExamples()
	for range 6 {
		h.frame()
	}
	w := &s.exw
	// Stops: search, three filters, Show source, Open as Project, Run, Close.
	if w.ring.n != 8 {
		t.Fatalf("stops %d, want 8", w.ring.n)
	}
	h.tab(4, 0)
	if w.ring.cur != 4 || !h.router.Source().Focused(&w.ring.park) {
		t.Fatalf("cur %d, want Show source", w.ring.cur)
	}
	h.press(key.NameReturn, 0)
	if !w.showSrc {
		t.Fatal("Enter on Show source did nothing")
	}
	h.tab(3, 0)
	if w.ring.cur != 7 {
		t.Fatalf("cur %d, want Close", w.ring.cur)
	}
	h.tab(1, 0) // wraps to the search field
	if w.ring.cur != 0 {
		t.Fatalf("cur %d, want search", w.ring.cur)
	}
	h.tab(1, key.ModShift) // and back to Close
	if w.ring.cur != 7 {
		t.Fatalf("cur %d, want Close", w.ring.cur)
	}
	h.press(key.NameSpace, 0)
	if w.open {
		t.Fatal("Space on Close did not close")
	}
}

// Tab walks the filter, the path box and the buttons of Tools.
func TestToolsRingReachesPathAndButtons(t *testing.T) {
	h := ringHarness(t)
	s := h.s
	var opened string
	s.xt.openURL = func(u string) error { opened = u; return nil }
	s.openTools("")
	for range 8 {
		h.frame()
	}
	x := &s.xt
	tl, ok := x.selected()
	if !ok || tl.Homepage == "" {
		t.Skip("no tool with a homepage is selected")
	}
	h.tab(1, 0)
	if x.ring.cur != 1 || !h.router.Source().Focused(&x.pathEd) {
		t.Fatalf("cur %d: the path box has no focus", x.ring.cur)
	}
	h.typeText("Z")
	if !strings.Contains(x.pathEd.Text(), "Z") {
		t.Fatalf("typed text missed the path box: %q", x.pathEd.Text())
	}
	idx := -1
	for i, b := range s.xtButtons() {
		if b.label == s.tr.T("xt_btn_homepage") {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("no homepage button")
	}
	// Stops: filter, path box, Use this path, then the buttons.
	h.tab(2+idx, 0)
	if x.ring.cur != 3+idx {
		t.Fatalf("cur %d, want %d", x.ring.cur, 3+idx)
	}
	h.press(key.NameReturn, 0)
	if opened != tl.Homepage {
		t.Fatalf("Enter on Open Homepage opened %q", opened)
	}
}
