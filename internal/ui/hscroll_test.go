package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/ide"
)

// The editor scrolls sideways with a swipe and Shift+wheel; every split view
// has its own offset, and a tab keeps it while another tab is shown.
func TestEditorScrollsSideways(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "src", "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	s := h.s
	s.ed.SetCaret(0)
	s.ed.InsertText("; " + strings.Repeat("long comment ", 40) + "\n")
	h.frame()
	h.press("\\", key.ModShortcut)
	if s.groupCount() != 2 {
		t.Fatalf("%d groups", s.groupCount())
	}
	groups := s.groups()
	a, b := groups[0].tabs[0].ed, groups[1].tabs[0].ed
	if a == b {
		t.Fatal("split views share an editor")
	}
	h.frame()
	h.frame()
	at := f32.Pt(float32(s.mainOrg.X+300), float32(s.mainOrg.Y+60))
	for _, ev := range []pointer.Event{
		{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(80, 0)},
		{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 40), Modifiers: key.ModShift},
	} {
		h.router.Queue(ev)
		h.frame()
	}
	if a.Left()+b.Left() == 0 {
		t.Fatal("neither view scrolled sideways")
	}
	if a.Left() != 0 && b.Left() != 0 {
		t.Fatalf("both views scrolled: %d and %d", a.Left(), b.Left())
	}
	scrolled := a
	if b.Left() != 0 {
		scrolled = b
	}
	want := scrolled.Left()
	s.openPath(filepath.Join(root, "src", "irq.asm"))
	h.frame()
	h.press(key.NameTab, key.ModCtrl)
	h.press(key.NameTab, key.ModCtrl|key.ModShift)
	h.frame()
	if scrolled.Left() != want {
		t.Fatalf("offset %d after a tab switch, want %d", scrolled.Left(), want)
	}
}

// The scroll position of a text tab is saved with the session and restored,
// clamped to the file when it has become shorter.
func TestScrollPositionIsRestoredWithTheSession(t *testing.T) {
	root := demoProject(t)
	file := filepath.Join(root, "readme.txt")
	body := strings.Repeat("; "+strings.Repeat("0123456789", 20)+"\n", 300)
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Path: root, Config: cfg})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	s.openPath(file)
	h.frame()
	// A text file wraps by default; this tab scrolls sideways instead.
	if !s.ed.Wrap() {
		t.Fatal("a .txt file does not wrap by default")
	}
	s.runCommand(ide.CmdViewWordWrap)
	s.ed.SetView(120, 40)
	h.frame()
	if s.ed.Top() != 120 || s.ed.Left() != 40 {
		t.Fatalf("view %d,%d", s.ed.Top(), s.ed.Left())
	}
	s.saveSession()

	find := func(h *harness) *tab {
		for _, g := range h.s.groups() {
			for _, tb := range g.tabs {
				if tb.od != nil && tb.od.doc.Name() == "readme.txt" {
					return tb
				}
			}
		}
		return nil
	}
	h2 := newHarnessOpts(t, Options{Config: cfg})
	h2.waitFor("restored", func() bool { return h2.s.wsLoaded && h2.s.groupCount() >= 1 && len(h2.s.groups()[0].tabs) > 1 })
	h2.frame()
	tb := find(h2)
	if tb == nil || tb.ed.Top() != 120 || tb.ed.Left() != 40 || tb.ed.Wrap() {
		t.Fatalf("restored view %v", tb)
	}

	// The file shrank: the position is clamped.
	if err := os.WriteFile(file, []byte("; short\n; lines\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h3 := newHarnessOpts(t, Options{Config: cfg})
	h3.waitFor("restored", func() bool { return h3.s.wsLoaded && h3.s.groupCount() >= 1 && len(h3.s.groups()[0].tabs) > 1 })
	h3.frame()
	h3.frame()
	tb = find(h3)
	if tb == nil || tb.ed.Top() > 2 || tb.ed.Left() != 0 {
		t.Fatalf("clamped view %d,%d", tb.ed.Top(), tb.ed.Left())
	}
}
