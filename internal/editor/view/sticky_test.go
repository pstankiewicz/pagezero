package view

import (
	"fmt"
	"image"
	"reflect"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/editor/buffer"
)

// stickySrc has a global label with 30 lines, then a .proc with a nested
// .proc in it, then a last label.
func stickySrc() string {
	var b strings.Builder
	b.WriteString("main:\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "  nop ; %d\n", i)
	}
	b.WriteString(".proc outer\n")
	b.WriteString(".proc inner\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "  lda #%d\n", i)
	}
	b.WriteString(".endproc\n")
	b.WriteString(".endproc\n")
	b.WriteString("last:\n")
	for i := 0; i < 30; i++ {
		b.WriteString("  rts\n")
	}
	return b.String()
}

func stickyHarness(t *testing.T) *harness {
	h := newHarness(t, stickySrc())
	h.ed.SetLanguage("asm")
	h.ed.SetSticky(true)
	h.frame()
	return h
}

func (h *harness) scrollTo(top int) {
	h.ed.SetView(top, 0)
	h.frame()
}

func TestStickyLinesByScroll(t *testing.T) {
	h := stickyHarness(t)
	// lines: 0 main, 1-30 nops, 31 .proc outer, 32 .proc inner, 33-62 lda,
	// 63 .endproc, 64 .endproc, 65 last, 66-95 rts
	for _, tc := range []struct {
		top  int
		want []int
	}{
		{0, nil},
		{1, []int{0}},
		{10, []int{0}},
		{31, []int{0, 31, 32}}, // main holds both procs: three levels, the most
		{33, []int{0, 31, 32}},
		{40, []int{0, 31, 32}},
		{66, []int{65}},
	} {
		h.scrollTo(tc.top)
		got := h.ed.StickyLines()
		if !reflect.DeepEqual(append([]int(nil), got...), tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
			t.Errorf("top %d: pinned %v, want %v", tc.top, got, tc.want)
		}
	}
}

func TestStickyOffAndSmallViews(t *testing.T) {
	h := stickyHarness(t)
	h.scrollTo(10)
	if len(h.ed.StickyLines()) == 0 {
		t.Fatal("nothing pinned")
	}
	h.ed.SetSticky(false)
	h.frame()
	if len(h.ed.StickyLines()) != 0 {
		t.Fatal("pinned while off")
	}
	h.ed.SetSticky(true)
	h.size.Y = 8 * h.ed.lineH // under ten lines: the code would be covered
	h.frame()
	if len(h.ed.StickyLines()) != 0 {
		t.Fatalf("pinned in a small view: %v", h.ed.StickyLines())
	}
	h.size.Y = 400
	h.ed.SetWrap(true)
	h.frame()
	if len(h.ed.StickyLines()) != 0 {
		t.Fatal("pinned while wrapping")
	}
}

func TestStickyClickJumps(t *testing.T) {
	h := stickyHarness(t)
	h.scrollTo(40)
	if got := h.ed.StickyLines(); !reflect.DeepEqual(got, []int{0, 31, 32}) {
		t.Fatalf("pinned %v", got)
	}
	// Click on the third pinned row.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(h.ed.gutterW+20), float32(2*h.ed.lineH+h.ed.lineH/2))})
	h.frame()
	line, _ := h.ed.Caret()
	if line != 32 {
		t.Fatalf("caret on line %d, want 32", line)
	}
	if top := h.ed.Top(); top > 32 || top < 29 {
		t.Fatalf("top %d: the header is not just under its parents", top)
	}
	// The header shows in a row below the pinned lines.
	pinned := h.ed.StickyLines()
	row := h.ed.visIndex(32) - h.ed.visIndex(h.ed.Top())
	if row < len(pinned) {
		t.Fatalf("the header is under the pinned lines: row %d, pinned %v", row, pinned)
	}
}

func TestStickyCaretNotUnderPins(t *testing.T) {
	h := stickyHarness(t)
	h.scrollTo(40)
	// Put the caret on the top line and press Up: it scrolls.
	h.ed.SetCaret(h.ed.Buf.LineStart(45))
	h.frame()
	for i := 0; i < 15; i++ {
		h.press(key.NameUpArrow, 0)
		line, _ := h.ed.Caret()
		row := h.ed.visIndex(line) - h.ed.visIndex(h.ed.Top())
		if row < h.ed.stickyRows() {
			t.Fatalf("caret line %d at row %d under %d pinned lines", line, row, h.ed.stickyRows())
		}
	}
}

func TestStickyFollowsEdits(t *testing.T) {
	h := stickyHarness(t)
	h.scrollTo(10)
	if got := h.ed.StickyLines(); !reflect.DeepEqual(got, []int{0}) {
		t.Fatalf("pinned %v", got)
	}
	// A new label at line 5 makes it the scope of line 10.
	h.ed.SetCaret(h.ed.Buf.LineStart(5))
	h.typeText("mid:\n")
	h.scrollTo(12)
	if got := h.ed.StickyLines(); !reflect.DeepEqual(got, []int{5}) {
		t.Fatalf("pinned %v after the edit", got)
	}
}

func TestScopeChainAtCaret(t *testing.T) {
	h := stickyHarness(t)
	var names []string
	for _, s := range h.ed.ScopeChain(40) {
		names = append(names, s.Name)
	}
	if !reflect.DeepEqual(names, []string{"main", "outer", "inner"}) {
		t.Fatalf("chain %v", names)
	}
}

func TestStickyIdleDrawsNothingNew(t *testing.T) {
	h := stickyHarness(t)
	h.scrollTo(40)
	h.frame()
	// No invalidation is requested by a frame without input.
	h.ops.Reset()
	if len(h.ed.Events()) != 0 {
		t.Fatal("events while idle")
	}
}

var _ = buffer.New

func bigAsm(n int) string {
	var b strings.Builder
	for i := 0; i < n/4; i++ {
		fmt.Fprintf(&b, "label%d:\n  lda #%d\n  sta $d020\n  rts\n", i, i%256)
	}
	return b.String()
}

func TestKeystrokeDoesNotRecomputeScopes(t *testing.T) {
	h := newHarness(t, bigAsm(30000))
	h.ed.SetLanguage("asm")
	h.ed.SetSticky(true)
	h.frame()
	h.scrollTo(100)
	runs := h.ed.sticky.runs
	if runs == 0 {
		t.Fatal("scopes never computed")
	}
	h.ed.SetCaret(h.ed.Buf.LineStart(50))
	h.typeText("x")
	h.typeText("y")
	if h.ed.sticky.runs != runs {
		t.Fatalf("a keystroke recomputed the scopes (%d runs)", h.ed.sticky.runs-runs)
	}
	if !h.ed.sticky.pending {
		t.Fatal("no recompute is due after the pause")
	}
	// A new line moves the stale scopes with the text.
	before := h.ed.Scopes()[30].Start
	h.typeText("\n")
	if got := h.ed.Scopes()[30].Start; got != before+1 {
		t.Fatalf("scope start %d, want %d", got, before+1)
	}
	time.Sleep(scopeDebounce + 20*time.Millisecond)
	h.frame()
	if h.ed.sticky.runs != runs+1 || h.ed.sticky.pending {
		t.Fatalf("not recomputed after the pause: runs %d pending %v", h.ed.sticky.runs-runs, h.ed.sticky.pending)
	}
}

func BenchmarkKeystroke30kLines(b *testing.B) {
	h := newHarness(b, bigAsm(30000))
	h.ed.SetLanguage("asm")
	h.ed.SetSticky(true)
	h.frame()
	h.scrollTo(100)
	h.ed.SetCaret(h.ed.Buf.LineStart(50))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.typeText("x")
	}
}

// TestStickyKeepsEveryLineNumber renders two pinned rows and checks that the
// gutter of the first one still holds the number, not only the last row.
func TestStickyKeepsEveryLineNumber(t *testing.T) {
	h := stickyHarness(t)
	h.scrollTo(33)
	if n := len(h.ed.StickyLines()); n < 2 {
		t.Fatalf("pinned %d lines, want at least 2", n)
	}
	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	h.frame()
	if err := w.Frame(&h.ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: w.Size()})
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	bg := h.ed.Style.Gutter
	for i := range h.ed.StickyLines() {
		ink := 0
		for y := i * h.ed.lineH; y < (i+1)*h.ed.lineH; y++ {
			for x := 0; x < h.ed.gutterW; x++ {
				c := img.RGBAAt(x, y)
				if absDiff(c.R, bg.R)+absDiff(c.G, bg.G)+absDiff(c.B, bg.B) > 60 {
					ink++
				}
			}
		}
		if ink == 0 {
			t.Errorf("pinned row %d has no line number in the gutter", i)
		}
	}
}
