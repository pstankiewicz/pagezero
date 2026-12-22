package view

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func hoverEvents(h *harness) (hov []HoverEvent, def []DefinitionEvent) {
	for _, ev := range h.ed.Events() {
		switch ev := ev.(type) {
		case HoverEvent:
			hov = append(hov, ev)
		case DefinitionEvent:
			def = append(def, ev)
		}
	}
	return
}

func TestHoverDwellAsksOnceAndShowsHelp(t *testing.T) {
	h := newHarness(t, "start: lda #1\n  rts\n")
	h.frame()
	t0 := time.Unix(100, 0)
	pt := image.Pt(h.ed.gutterW+3*int(h.ed.advance)/64, h.ed.lineH/2)
	h.ed.hoverMove(pt, t0)
	if next := h.ed.hoverTick(t0.Add(100 * time.Millisecond)); next.IsZero() {
		t.Fatal("the timer is not asked for again")
	}
	if hov, _ := hoverEvents(h); len(hov) != 0 {
		t.Fatal("asked before the dwell time")
	}
	if next := h.ed.hoverTick(t0.Add(hoverDwell)); !next.IsZero() {
		t.Fatal("timer still running")
	}
	hov, _ := hoverEvents(h)
	if len(hov) != 1 || hov[0].Offset != 3 {
		t.Fatalf("events %+v", hov)
	}
	h.ed.hoverTick(t0.Add(2 * time.Second))
	if hov, _ := hoverEvents(h); len(hov) != 0 {
		t.Fatal("asked twice")
	}
	h.ed.ShowHover(HoverInfo{Start: 0, End: 5, Lines: []HoverLine{{Text: "**start**", Bold: true}, {Text: "label"}}})
	h.frame() // draws the box
	if !h.ed.HoverShown() {
		t.Fatal("not shown")
	}
	// Moving inside the word keeps it, moving away closes it.
	h.ed.hoverMove(image.Pt(pt.X+2, pt.Y), t0)
	if h.ed.hov.info == nil {
		t.Fatal("closed inside the word")
	}
	h.ed.hoverMove(image.Pt(h.ed.gutterW+10*int(h.ed.advance)/64, pt.Y), t0)
	if h.ed.hov.info != nil {
		t.Fatal("still open outside the word")
	}
	// An edit drops help made for the old text.
	h.ed.ShowHover(HoverInfo{Start: 0, End: 5, Lines: []HoverLine{{Text: "x"}}})
	h.typeText("a")
	h.ed.hoverTick(t0)
	if h.ed.hov.info != nil {
		t.Fatal("help survived an edit")
	}
}

func TestHoverNotAskedPastTheEndOfALine(t *testing.T) {
	h := newHarness(t, "nop\n")
	h.frame()
	t0 := time.Unix(1, 0)
	h.ed.hoverMove(image.Pt(h.ed.gutterW+40*int(h.ed.advance)/64, h.ed.lineH/2), t0)
	h.ed.hoverTick(t0.Add(time.Second))
	if hov, _ := hoverEvents(h); len(hov) != 0 {
		t.Fatalf("asked past the end of the line: %+v", hov)
	}
}

func TestInfoColumnTooltip(t *testing.T) {
	h := newHarness(t, "lda #1\nrts\n")
	h.ed.Info = func(line int) InfoCell { return InfoCell{OK: true, Addr: 0x1000, Bytes: 2, Cycles: 2} }
	h.ed.InfoTip = func(line int) string {
		if line == 0 {
			return "LDA #nn: 2 cycles, 2 bytes"
		}
		return ""
	}
	h.frame()
	e := h.ed
	x := e.gutterW - e.foldColW() - e.infoW()/2
	t0 := time.Unix(5, 0)
	e.hoverMove(image.Pt(x, e.lineH/2), t0)
	e.hoverTick(t0.Add(hoverDwell))
	if !e.hov.hasTip || e.hov.tip != "LDA #nn: 2 cycles, 2 bytes" {
		t.Fatalf("tip %+v", e.hov)
	}
	h.frame()
	e.hoverMove(image.Pt(x, e.lineH+e.lineH/2), t0)
	e.hoverTick(t0.Add(hoverDwell))
	if e.hov.hasTip {
		t.Fatal("a line without a tip shows one")
	}
}

func TestShortcutClickAsksForDefinition(t *testing.T) {
	h := newHarness(t, "loop: bne loop\n")
	h.frame()
	e := h.ed
	e.pressText(key.ModShortcut, image.Pt(e.gutterW+11*int(e.advance)/64, e.lineH/2))
	_, def := hoverEvents(h)
	if len(def) != 1 || def[0].Offset != 11 {
		t.Fatalf("events %+v", def)
	}
	e.pressText(0, image.Pt(e.gutterW+2*int(e.advance)/64, e.lineH/2))
	if _, def := hoverEvents(h); len(def) != 0 {
		t.Fatal("a plain click asked")
	}
}

func TestCompletionKeepsAsmWordCharacters(t *testing.T) {
	h := newHarness(t, "    !b")
	h.ed.SetCaret(6)
	h.ed.CompleteTriggers = "!"
	h.ed.ShowCompletionKeep([]CompletionItem{{Label: "!byte", Insert: "!byte"}, {Label: "lda", Insert: "lda"}}, 4, "!.@")
	if !h.ed.CompletionOpen() || len(h.ed.cmp.items) != 1 {
		t.Fatalf("popup %+v", h.ed.cmp)
	}
	h.ed.CloseCompletion()
	h.ed.ShowCompletion([]CompletionItem{{Label: "!byte", Insert: "!byte"}}, 4)
	if h.ed.CompletionOpen() {
		t.Fatal("a ! is not part of a word without keep")
	}
	h.ed.SetCaret(4)
	h.ed.InsertText("")
	h.typeText("!")
	asked := false
	for _, ev := range h.ed.Events() {
		if _, ok := ev.(CompleteEvent); ok {
			asked = true
		}
	}
	if !asked {
		t.Fatal("the trigger character did not ask")
	}
}

func TestHoverFitStaysInThePane(t *testing.T) {
	const lh, pad = 20, 6
	for _, paneH := range []int{100, 150, 250, 400} {
		for anchor := 0; anchor+lh <= paneH; anchor += lh {
			for _, n := range []int{1, 3, 8, 20, 40} {
				y, rows := hoverFit(anchor, lh, pad, paneH, n)
				if rows < 1 || rows > n {
					t.Fatalf("pane %d anchor %d n %d: rows %d", paneH, anchor, n, rows)
				}
				bottom := y + rows*lh + pad
				if y < 0 {
					t.Fatalf("pane %d anchor %d n %d: top %d above the pane", paneH, anchor, n, y)
				}
				// A box that has room must end inside the pane and keep the line free.
				room := max(anchor, paneH-anchor-lh)
				if room >= lh+pad && bottom > paneH {
					t.Fatalf("pane %d anchor %d n %d: bottom %d past the pane", paneH, anchor, n, bottom)
				}
				if y < anchor+lh && bottom > anchor {
					t.Fatalf("pane %d anchor %d n %d: box covers its line (%d..%d)", paneH, anchor, n, y, bottom)
				}
			}
		}
	}
}

func TestHoverLongHelpScrollsInALowPane(t *testing.T) {
	h := newHarness(t, "nop\nnop\nnop\nnop\nnop\n")
	h.size = image.Pt(800, 150)
	h.frame()
	var lines []HoverLine
	for i := 0; i < 20; i++ {
		lines = append(lines, HoverLine{Text: "row " + string(rune('a'+i))})
	}
	h.ed.ShowHover(HoverInfo{Start: 0, End: 3, Lines: lines})
	h.frame()
	hv := &h.ed.hov
	if hv.box.Empty() || hv.box.Min.Y < 0 || hv.box.Max.Y > h.size.Y {
		t.Fatalf("box %v not inside the pane", hv.box)
	}
	if hv.rows >= 20 || hv.rows < 1 {
		t.Fatalf("rows %d: expected a cut list", hv.rows)
	}
	// A move over the box keeps it; the wheel scrolls it, not the editor.
	in := image.Pt(hv.box.Min.X+4, hv.box.Min.Y+4)
	h.ed.hoverMove(in, h.clock())
	if h.ed.hov.info == nil {
		t.Fatal("help closed by a move over itself")
	}
	top := h.ed.top
	h.router.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(float32(in.X), float32(in.Y)), Scroll: f32.Pt(0, float32(3*h.ed.lineH))})
	h.frame()
	if h.ed.top != top || h.ed.hov.top != 3 {
		t.Fatalf("editor top %d (want %d), help top %d (want 3)", h.ed.top, top, h.ed.hov.top)
	}
	h.router.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(float32(in.X), float32(in.Y)), Scroll: f32.Pt(0, 1e6)})
	h.frame()
	if got := h.ed.hov.top; got != 20-h.ed.hov.rows {
		t.Fatalf("scrolled to %d, want %d", got, 20-h.ed.hov.rows)
	}
}

// The help box is as wide as its longest line at the exact (fractional)
// advance plus padding on both sides: the last glyph never touches the border.
func TestHoverBoxFitsTheTextWithPadding(t *testing.T) {
	h := newHarness(t, "start: lda #1\n  rts\n")
	h.frame()
	text := "2 bajty, 2 cykle, 4+1 strona"
	h.ed.ShowHover(HoverInfo{Start: 0, End: 5, Lines: []HoverLine{{Text: text}}})
	h.frame()
	cols := len([]rune(text))
	if got, need := h.ed.hov.box.Dx(), (cols*int(h.ed.advance)+63)/64+2; got < need+2 {
		t.Fatalf("box %d px wide, text needs %d plus padding", got, need)
	}
}
