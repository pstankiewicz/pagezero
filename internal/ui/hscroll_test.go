package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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
