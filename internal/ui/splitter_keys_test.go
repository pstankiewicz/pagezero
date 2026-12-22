package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"pagezero/internal/ide"
)

func splitRig(t *testing.T) *harness {
	t.Helper()
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	for range 4 {
		h.frame()
	}
	return h
}

func (h *harness) focusTag(tag any) {
	h.t.Helper()
	h.router.Source().Execute(key.FocusCmd{Tag: tag})
	h.frame()
	h.frame()
}

func (h *harness) mouseAt(k pointer.Kind, p image.Point) {
	h.router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(p.X), float32(p.Y))})
	h.frame()
	h.frame()
}

// U58-P1: the explorer splitter takes the keyboard; Left and Right resize it
// (Shift for a bigger step) and no window command runs.
func TestExplorerSplitterKeyboard(t *testing.T) {
	h := splitRig(t)
	s := h.s
	ran := recordCommands(h)
	h.focusTag(&s.exp.bar.tag)
	if !s.exp.bar.focus {
		t.Fatal("the splitter did not get the keyboard")
	}
	w0 := s.exp.width
	h.press(key.NameRightArrow, 0)
	if s.exp.width != w0+splitKeyDp {
		t.Fatalf("Right: width %d, want %d", s.exp.width, w0+splitKeyDp)
	}
	h.press(key.NameLeftArrow, key.ModShift)
	if s.exp.width != w0+splitKeyDp-splitKeyBigDp {
		t.Fatalf("Shift+Left: width %d", s.exp.width)
	}
	if len(*ran) != 0 {
		t.Fatalf("window commands ran: %v", *ran)
	}
	if _, ok := h.find(semantic.Button, s.tr.T("a11y_splitter_explorer")); !ok {
		t.Error("the splitter has no accessible name")
	}
}

// U58-P1, R3: Escape during a drag puts the size back, and so does a cancelled
// pointer.
func TestExplorerSplitterEscapeAndCancelRestore(t *testing.T) {
	h := splitRig(t)
	s := h.s
	w0 := s.exp.width
	bar := image.Pt(h.sidebarPx()+2, 200)
	h.mouseAt(pointer.Move, bar)
	h.mouseAt(pointer.Press, bar)
	h.mouseAt(pointer.Move, bar.Add(image.Pt(40, 0)))
	if s.exp.width <= w0 {
		t.Fatalf("the drag did not widen the explorer: %d", s.exp.width)
	}
	h.press(key.NameEscape, 0)
	if s.exp.width != w0 {
		t.Fatalf("Escape: width %d, want %d", s.exp.width, w0)
	}
	h.mouseAt(pointer.Move, bar.Add(image.Pt(80, 0)))
	h.mouseAt(pointer.Release, bar.Add(image.Pt(80, 0)))
	if s.exp.width != w0 {
		t.Fatalf("the cancelled drag went on: %d", s.exp.width)
	}
	// A pointer cancel does the same.
	bar = image.Pt(h.sidebarPx()+2, 200)
	h.mouseAt(pointer.Move, bar)
	h.mouseAt(pointer.Press, bar)
	h.mouseAt(pointer.Move, bar.Add(image.Pt(40, 0)))
	h.router.Queue(pointer.Event{Kind: pointer.Cancel, Source: pointer.Mouse})
	h.frame()
	h.frame()
	if s.exp.width != w0 {
		t.Fatalf("Cancel: width %d, want %d", s.exp.width, w0)
	}
}

func (h *harness) sidebarPx() int {
	return h.s.sidebarWidthPx(h.gtxNow())
}

// The editor split bars take the keyboard too.
func TestGroupSplittersKeyboardAndEscape(t *testing.T) {
	h := splitRig(t)
	s := h.s
	s.runCommand(ide.CmdViewSplitRight)
	h.frame()
	h.frame()
	g := &s.grid
	if len(g.rows[0]) != 2 {
		t.Skip("no split command in this build")
	}
	h.focusTag(&g.vbar[0].tag)
	if !g.vbar[0].focus {
		t.Fatal("the column bar did not get the keyboard")
	}
	r0 := g.colRatio[0]
	h.press(key.NameRightArrow, 0)
	if g.colRatio[0] <= r0 {
		t.Fatalf("Right: ratio %v -> %v", r0, g.colRatio[0])
	}
	h.press(key.NameLeftArrow, 0)
	if d := g.colRatio[0] - r0; d > 0.001 || d < -0.001 {
		t.Fatalf("Left did not undo Right: %v -> %v", r0, g.colRatio[0])
	}
}
