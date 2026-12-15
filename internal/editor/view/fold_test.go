package view

import (
	"reflect"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/editor/buffer"
)

const foldSrc = `main:
  lda #0
  sta $d020
  rts
other:
  nop
  nop
.proc p
  nop
.endproc
tail`

//	0 main:        region 0-3
//	1   lda #0
//	2   sta $d020
//	3   rts
//	4 other:       region 4-6
//	5   nop
//	6   nop
//	7 .proc p      region 7-8 (.endproc stays visible)
//	8   nop
//	9 .endproc
//	10 tail

func foldHarness(t *testing.T) *harness {
	h := newHarness(t, foldSrc)
	h.ed.SetLanguage("asm")
	return h
}

func (h *harness) folded() []int { return h.ed.FoldedLines() }

func TestFoldMapsLines(t *testing.T) {
	h := foldHarness(t)
	if !h.ed.Fold(0) || !h.ed.Fold(7) {
		t.Fatal("no region to fold")
	}
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 7}) {
		t.Fatalf("folded %v", got)
	}
	// Hidden: 1-3 and 8.
	for v, line := range []int{0, 4, 5, 6, 7, 9, 10} { // the visible lines
		if got := h.ed.visIndex(line); got != v {
			t.Errorf("visIndex(%d) = %d, want %d", line, got, v)
		}
	}
	for v, line := range []int{0, 4, 5, 6, 7, 9, 10} {
		if got := h.ed.lineOfVis(v); got != line {
			t.Errorf("lineOfVis(%d) = %d, want %d", v, got, line)
		}
	}
	if got := h.ed.visTotal(); got != 7 {
		t.Errorf("visTotal %d, want 7", got)
	}
	if got := h.ed.nextVisible(0); got != 4 {
		t.Errorf("nextVisible(0) = %d", got)
	}
	if got := h.ed.prevVisible(4); got != 0 {
		t.Errorf("prevVisible(4) = %d", got)
	}
	if got := h.ed.prevVisible(9); got != 7 {
		t.Errorf("prevVisible(9) = %d", got)
	}
	h.frame() // draws with folds
}

func TestFoldCaretMovesSkipHiddenLines(t *testing.T) {
	h := foldHarness(t)
	h.ed.Fold(0)
	h.ed.SetCaret(0)
	h.press(key.NameDownArrow, 0)
	if line, _ := h.ed.Caret(); line != 4 {
		t.Fatalf("down from the header: line %d, want 4", line)
	}
	h.press(key.NameUpArrow, 0)
	if line, _ := h.ed.Caret(); line != 0 {
		t.Fatalf("up: line %d, want 0", line)
	}
	h.press(key.NameEnd, 0)
	h.press(key.NameRightArrow, 0) // over the fold
	if line, col := h.ed.Caret(); line != 4 || col != 0 {
		t.Fatalf("right at the end of the header: %d:%d, want 4:0", line, col)
	}
	h.press(key.NameLeftArrow, 0)
	if line, _ := h.ed.Caret(); line != 0 {
		t.Fatalf("left: line %d, want the header", line)
	}
	h.press(key.NameEnd, key.ModShortcut)
	h.press(key.NameHome, key.ModShortcut)
	if line, _ := h.ed.Caret(); line != 0 {
		t.Fatalf("Ctrl+Home: line %d", line)
	}
}

func TestFoldPullsCaretsOut(t *testing.T) {
	h := foldHarness(t)
	h.ed.SetCaret(h.ed.Buf.LineStart(2) + 3)
	h.ed.AddCaret(h.ed.Buf.LineStart(10))
	h.ed.Fold(0)
	got := h.ed.Carets()
	want := []buffer.Sel{sel(5, 5), sel(h.ed.Buf.LineStart(10), h.ed.Buf.LineStart(10))}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("carets %v, want %v", got, want)
	}
}

func TestSetCaretUnfolds(t *testing.T) {
	h := foldHarness(t)
	h.ed.Fold(0)
	h.ed.SetCaret(h.ed.Buf.LineStart(2))
	if h.ed.IsFolded(0) {
		t.Fatal("the fold around the caret stays closed")
	}
}

func TestFoldShiftsWithEdits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   func(h *harness)
		folded []int
	}{
		{"line inserted above", func(h *harness) {
			h.ed.SetCaret(0)
			h.press(key.NameHome, key.ModShortcut)
			h.press(key.NameReturn, 0) // splits line 0 at column 0: pushes it down
		}, []int{1, 8}},
		{"newline typed at the end of a line above", func(h *harness) {
			h.ed.SetCaret(h.ed.Buf.LineEnd(3))
			h.ed.Unfold(0)
			h.ed.Fold(7)
			h.ed.SetCaret(h.ed.Buf.LineEnd(5))
			h.typeText("\n")
		}, []int{8}},
		{"typing on the header keeps the fold", func(h *harness) {
			h.ed.SetCaret(h.ed.Buf.LineEnd(0))
			h.typeText(" ; note")
		}, []int{0, 7}},
		{"line deleted above", func(h *harness) {
			// Select the whole line 4-6 region's first line "other:" and delete
			// its line break, which joins it with the next one.
			h.ed.Unfold(0)
			h.ed.Fold(7)
			h.ed.SetCaret(h.ed.Buf.LineEnd(4))
			h.press(key.NameDeleteForward, 0)
		}, []int{6}},
		{"enter in the middle of a header unfolds it", func(h *harness) {
			h.ed.SetCaret(h.ed.Buf.LineStart(0) + 2)
			h.press(key.NameReturn, 0)
		}, []int{8}},
		{"enter at the end of a header unfolds it", func(h *harness) {
			h.ed.SetCaret(h.ed.Buf.LineEnd(0))
			h.press(key.NameReturn, 0)
		}, []int{8}},
		{"edit that reaches into hidden lines unfolds", func(h *harness) {
			h.ed.Buf.Edit(h.ed.Buf.LineStart(2), h.ed.Buf.LineStart(2)+1, nil, buffer.Other)
			h.ed.Buf.Edit(h.ed.Buf.LineEnd(2), h.ed.Buf.LineEnd(2), []byte("\n"), buffer.Other)
		}, []int{8}},
		{"delete across headers unfolds both", func(h *harness) {
			h.ed.Buf.Edit(h.ed.Buf.LineStart(3), h.ed.Buf.LineStart(8), nil, buffer.Other)
		}, nil},
		{"edit below the folds leaves them", func(h *harness) {
			h.ed.SetCaret(h.ed.Buf.LineEnd(10))
			h.typeText("\nmore\n")
		}, []int{0, 7}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := foldHarness(t)
			h.ed.Fold(0)
			h.ed.Fold(7)
			tc.edit(h)
			h.frame()
			got := h.folded()
			if len(got) == 0 && len(tc.folded) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.folded) {
				t.Fatalf("folded %v, want %v\ntext:\n%s", got, tc.folded, h.text())
			}
		})
	}
}

func TestFoldShiftWithMultipleCarets(t *testing.T) {
	h := foldHarness(t)
	h.ed.Fold(7)
	// A new line above the fold at two places.
	h.ed.SetCarets([]buffer.Sel{sel(h.ed.Buf.LineEnd(0), h.ed.Buf.LineEnd(0)), sel(h.ed.Buf.LineEnd(5), h.ed.Buf.LineEnd(5))})
	h.press(key.NameReturn, 0)
	if got := h.folded(); !reflect.DeepEqual(got, []int{9}) {
		t.Fatalf("folded %v, want [9]", got)
	}
	h.press("Z", key.ModShortcut)
	h.ed.Fold(7)
	if got := h.folded(); !reflect.DeepEqual(got, []int{7}) {
		t.Fatalf("after undo and fold: %v", got)
	}
}

func TestFoldAllAndUnfoldAllChords(t *testing.T) {
	h := foldHarness(t)
	h.press("K", key.ModShortcut)
	h.press("0", key.ModShortcut)
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 4, 7}) {
		t.Fatalf("fold all: %v", got)
	}
	h.press("K", key.ModShortcut)
	h.press("J", key.ModShortcut)
	if got := h.folded(); len(got) != 0 {
		t.Fatalf("unfold all: %v", got)
	}
	// "0" without the chord does nothing.
	h.press("0", key.ModShortcut)
	if got := h.folded(); len(got) != 0 {
		t.Fatalf("a lone Ctrl+0 folded: %v", got)
	}
}

func TestFoldCommentsChord(t *testing.T) {
	h := newHarness(t, "; one\n; two\nlda #0\n")
	h.ed.SetLanguage("asm")
	h.press("8", key.ModShortcut)
	if h.ed.IsFolded(0) {
		t.Fatal("a lone Ctrl+8 folded")
	}
	h.press("K", key.ModShortcut)
	h.press("8", key.ModShortcut)
	if !h.ed.IsFolded(0) {
		t.Fatal("Ctrl+K Ctrl+8 did not fold the comment run")
	}
}

func TestFoldAtCaretKeys(t *testing.T) {
	h := foldHarness(t)
	h.ed.SetCaret(h.ed.Buf.LineStart(2)) // inside region 0-3, not on its header
	h.press("[", key.ModShortcut|key.ModShift)
	if got := h.folded(); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("fold: %v", got)
	}
	if line, _ := h.ed.Caret(); line != 0 {
		t.Fatalf("the caret stays on line %d inside the fold", line)
	}
	h.press("]", key.ModShortcut|key.ModShift)
	if got := h.folded(); len(got) != 0 {
		t.Fatalf("unfold: %v", got)
	}
	// On a header: folds its own region; again: the enclosing region (none).
	h.ed.SetCaret(h.ed.Buf.LineStart(7))
	h.press("[", key.ModShortcut|key.ModShift)
	if got := h.folded(); !reflect.DeepEqual(got, []int{7}) {
		t.Fatalf("fold on header: %v", got)
	}
}

func TestFoldInnermostEnclosingRegion(t *testing.T) {
	h := newHarness(t, "a {\n  b {\n    c\n    d\n  }\n}\n")
	h.ed.SetLanguage("")
	h.ed.SetCaret(h.ed.Buf.LineStart(3))
	h.press("[", key.ModShortcut|key.ModShift)
	if got := h.folded(); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("first fold: %v", got)
	}
	// The caret is on the header of the inner fold now: folding again takes
	// the region around it.
	h.press("[", key.ModShortcut|key.ModShift)
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 1}) {
		t.Fatalf("second fold: %v", got)
	}
}

func TestFoldStateGetSet(t *testing.T) {
	h := foldHarness(t)
	h.ed.SetFoldedLines([]int{7, 0, 2 /* no region */, 99})
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 7}) {
		t.Fatalf("restored %v", got)
	}
	saved := h.folded()
	h.ed.UnfoldAll()
	h.ed.SetFoldedLines(saved)
	if got := h.folded(); !reflect.DeepEqual(got, saved) {
		t.Fatalf("round trip %v", got)
	}
	// Many lines go through the one-pass path.
	h.ed.SetFoldedLines([]int{0, 4, 7, 7, 7, 7, 7, 7, 7, 7, 7})
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 4, 7}) {
		t.Fatalf("many: %v", got)
	}
	h.ed.SetFoldedLines(nil)
	if len(h.folded()) != 0 {
		t.Fatal("not cleared")
	}
}

func TestFoldGutterClick(t *testing.T) {
	h := foldHarness(t)
	e := h.ed
	x := float32(e.gutterW - e.foldColW()/2)
	click := func(row int) {
		h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, float32(row*e.lineH+e.lineH/2))})
		h.router.Queue(pointer.Event{Kind: pointer.Release, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, float32(row*e.lineH+e.lineH/2))})
		h.frame()
	}
	click(0)
	if got := h.folded(); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("click folded %v", got)
	}
	if line, _ := e.Caret(); line != 0 {
		t.Fatalf("the click moved the caret to line %d", line)
	}
	click(1) // row 1 is line 4 now
	if got := h.folded(); !reflect.DeepEqual(got, []int{0, 4}) {
		t.Fatalf("second click %v", got)
	}
	click(0)
	if got := h.folded(); !reflect.DeepEqual(got, []int{4}) {
		t.Fatalf("unfold click %v", got)
	}
}

func TestBreakpointGutterAndLineNumbersWithFolds(t *testing.T) {
	h := foldHarness(t)
	h.ed.Marks = func(line int) Mark {
		if line == 4 {
			return MarkBreak
		}
		return MarkNone
	}
	h.ed.Fold(0)
	h.frame()
	// Row 1 shows line 4 (number 5): the click reports the buffer line.
	y := float32(h.ed.lineH + h.ed.lineH/2)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(h.ed.markW)/2, y)})
	h.frame()
	ev := h.ed.Events()
	if len(ev) != 1 || ev[0] != (GutterClick{Line: 4}) {
		t.Fatalf("events %+v", ev)
	}
}

func TestMouseClickUnderFoldHitsRightLine(t *testing.T) {
	h := foldHarness(t)
	h.ed.Fold(0)
	h.frame()
	h.click(4, 2, 0) // line 4 is on row 1
	h.release()
	if line, col := h.ed.Caret(); line != 4 || col != 2 {
		t.Fatalf("caret at %d:%d, want 4:2", line, col)
	}
}

func TestScrollWithFolds(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		sb.WriteString("label:\n  nop\n  nop\n")
	}
	h := newHarness(t, sb.String())
	h.ed.SetLanguage("asm")
	h.ed.FoldAll()
	if got := h.ed.visTotal(); got != 201 { // 200 headers and the empty last line
		t.Fatalf("visible lines %d, want 201", got)
	}
	h.ed.SetCaret(h.ed.Buf.LineStart(3 * 150))
	h.frame()
	if line, _ := h.ed.Caret(); line != 450 {
		t.Fatalf("caret line %d", line)
	}
	if h.ed.top > 450 || h.ed.visIndex(450)-h.ed.visIndex(h.ed.top) >= h.ed.visLines {
		t.Fatalf("caret line not visible: top %d", h.ed.top)
	}
	h.press(key.NamePageUp, 0)
	if line, _ := h.ed.Caret(); line != 3*(150-(h.ed.visLines-1)) {
		t.Fatalf("page up: line %d", line)
	}
}

func TestFoldWithCRLF(t *testing.T) {
	h := newHarness(t, "")
	h.ed.Buf = buffer.New([]byte("a:\r\n  b\r\n  c\r\nd:\r\n  e\r\n"))
	h.ed.Close()
	h.ed.unlisten = h.ed.Buf.AddOnChange(h.ed.onChange)
	h.ed.HL.Reset()
	h.ed.SetCaret(0)
	h.ed.Fold(0)
	if got := h.folded(); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("folded %v", got)
	}
	h.ed.SetCaret(h.ed.Buf.LineEnd(3))
	h.typeText("\nz")
	var sb strings.Builder
	h.ed.Buf.Encode(&byteWriter{&sb})
	if want := "a:\r\n  b\r\n  c\r\nd:\r\n  e\r\n"; strings.Count(sb.String(), "\r\n") != strings.Count(want, "\r\n")+1 || strings.Contains(strings.ReplaceAll(sb.String(), "\r\n", ""), "\n") {
		t.Fatalf("encoded %q", sb.String())
	}
}

type byteWriter struct{ b *strings.Builder }

func (w *byteWriter) Write(p []byte) (int, error) { return w.b.Write(p) }

func TestFoldCommentsAndMarker(t *testing.T) {
	src := "; one\n; two\n; three\nlda #0\n; lone\nsta $d020\n  // a\n  // b\nrts\n"
	h := newHarness(t, src)
	h.ed.SetLanguage("asm")
	if n := h.ed.FoldComments(); n != 2 {
		t.Fatalf("folded %d runs, want 2", n)
	}
	if !h.ed.IsFolded(0) || h.ed.IsFolded(4) || !h.ed.IsFolded(6) {
		t.Fatalf("folded: 0=%v 4=%v 6=%v", h.ed.IsFolded(0), h.ed.IsFolded(4), h.ed.IsFolded(6))
	}
	if got := h.ed.FoldMarker(0); got != "… 2" {
		t.Fatalf("marker %q", got)
	}
	if got := h.ed.FoldMarker(3); got != "…" {
		t.Fatalf("marker of a line without a fold %q", got)
	}
}
