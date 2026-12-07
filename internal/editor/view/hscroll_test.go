package view

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/c64/pettext"
)

// longLines is a text whose second line is far wider than the view.
func longLines() string {
	return "lda #0\n; " + strings.Repeat("0123456789", 40) + "\nrts\n"
}

func (h *harness) scroll(dx, dy float32, mods key.Modifiers) {
	h.router.Queue(pointer.Event{Kind: pointer.Scroll, Position: f32.Pt(300, 100), Scroll: f32.Pt(dx, dy), Modifiers: mods})
	h.frame()
}

func TestHScrollSwipeAndShiftWheel(t *testing.T) {
	h := newHarness(t, longLines())
	h.frame()
	e := h.ed
	if e.widest < 400 {
		t.Fatalf("widest %d: the long line was not measured", e.widest)
	}
	adv := float32(int(e.advance) / 64)
	h.scroll(10*adv, 0, 0)
	if e.left != 10 {
		t.Fatalf("swipe: left %d, want 10", e.left)
	}
	h.scroll(-3*adv, 0, 0)
	if e.left != 7 {
		t.Fatalf("swipe back: left %d, want 7", e.left)
	}
	top := e.top
	h.scroll(0, 5*adv, key.ModShift)
	if e.left != 12 || e.top != top {
		t.Fatalf("Shift+wheel: left %d (want 12), top %d (want %d)", e.left, e.top, top)
	}
	h.scroll(-1000*adv, 0, 0)
	if e.left != 0 {
		t.Fatalf("far left: left %d", e.left)
	}
	h.scroll(100000*adv, 0, 0)
	if want := e.maxLeft(); e.left != want || want == 0 {
		t.Fatalf("far right: left %d, want %d", e.left, want)
	}
	if e.left+e.visCols > e.widest+marginRight {
		t.Fatalf("scrolled past the widest line: left %d cols %d widest %d", e.left, e.visCols, e.widest)
	}
}

func TestHScrollCaretFollows(t *testing.T) {
	h := newHarness(t, longLines())
	e := h.ed
	inView := func(what string) {
		t.Helper()
		if c := e.displayCol(e.CaretOffset()); c < e.left || c >= e.left+e.visCols {
			t.Fatalf("%s: caret col %d not in view (left %d, %d cols)", what, c, e.left, e.visCols)
		}
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameEnd, 0)
	if e.left == 0 {
		t.Fatal("End on a long line did not scroll")
	}
	inView("End")
	h.press(key.NameHome, 0)
	if e.left != 0 {
		t.Fatalf("Home: left %d, want 0", e.left)
	}
	h.press(key.NameEnd, 0)
	h.typeText(strings.Repeat("x", 30))
	inView("typing")
	if c := e.displayCol(e.CaretOffset()); c > e.left+e.visCols-marginRight+1 {
		t.Fatalf("no right margin: caret %d, left %d, cols %d", c, e.left, e.visCols)
	}
	// The caret scrolled out of view to the right: moving left brings it back.
	e.SetLeft(0)
	h.press(key.NameLeftArrow, 0)
	inView("left arrow")
	// Another line: the caret column stays in view.
	h.press(key.NameUpArrow, 0)
	inView("up arrow")
}

func TestHScrollHitTesting(t *testing.T) {
	h := newHarness(t, longLines())
	e := h.ed
	h.frame()
	e.ScrollCols(50)
	h.frame()
	if e.left != 50 {
		t.Fatalf("left %d", e.left)
	}
	h.click(1, 10, 0)
	h.release()
	if got, want := e.CaretOffset(), e.Buf.LineStart(1)+60; got != want {
		t.Fatalf("click at screen col 10: offset %d, want %d", got, want)
	}
}

func TestHScrollDragPastEdge(t *testing.T) {
	h := newHarness(t, longLines())
	e := h.ed
	h.click(1, 5, 0)
	start := e.CaretOffset()
	right := f32.Pt(float32(e.size.X-e.mm.w+30), float32(e.lineH+e.lineH/2))
	for i := 0; i < 5; i++ {
		h.now = time.Unix(100, 0).Add(time.Duration(i) * 50 * time.Millisecond)
		h.router.Queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: right})
		h.frame()
	}
	if e.left < 5 {
		t.Fatalf("drag past the right edge: left %d", e.left)
	}
	lo, hi := e.Selection()
	if lo != start || hi < e.Buf.LineStart(1)+e.left+e.visCols-2 {
		t.Fatalf("selection %d-%d does not follow the drag (start %d)", lo, hi, start)
	}
	// Held still: a later frame scrolls on without a pointer event.
	left := e.left
	h.now = h.now.Add(100 * time.Millisecond)
	h.frame()
	if e.left <= left {
		t.Fatalf("held pointer did not scroll on: left %d", e.left)
	}
	h.release()
	left = e.left
	h.now = h.now.Add(time.Second)
	h.frame()
	if e.left != left {
		t.Fatal("scrolled after release")
	}
	// And back to the left.
	h.click(1, 20, 0)
	farLeft := f32.Pt(float32(e.gutterW-20), float32(e.lineH+e.lineH/2))
	for i := 0; i < 400 && e.left > 0; i++ {
		h.now = h.now.Add(50 * time.Millisecond)
		h.router.Queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: farLeft})
		h.frame()
	}
	h.release()
	if e.left != 0 {
		t.Fatalf("drag past the left edge: left %d", e.left)
	}
}

func TestHScrollEditShrinksRange(t *testing.T) {
	h := newHarness(t, longLines())
	e := h.ed
	h.press(key.NameDownArrow, 0)
	h.press(key.NameEnd, 0)
	wide := e.widest
	h.press(key.NameHome, key.ModShift)
	h.press(key.NameDeleteBackward, 0)
	h.frame()
	if e.widest >= wide || e.left != 0 {
		t.Fatalf("widest %d (was %d), left %d", e.widest, wide, e.left)
	}
}

func TestHScrollIndependentViews(t *testing.T) {
	a := newHarness(t, longLines())
	b := newHarness(t, longLines())
	a.frame()
	b.frame()
	a.ed.ScrollCols(25)
	a.frame()
	b.frame()
	if a.ed.left != 25 || b.ed.left != 0 {
		t.Fatalf("left %d and %d, want 25 and 0", a.ed.left, b.ed.left)
	}
}

func TestHScrollShot(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("PZ_SHOTS not set")
	}
	src := "; hscroll\n\tlda #$00\n\tsta $d020 ; " + strings.Repeat("a long comment, ", 14) + "\n\trts\n"
	h := newHarness(t, src)
	h.size = image.Pt(480, 160)
	h.frame()
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	h.press(key.NameEnd, 0)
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
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "editor-hscroll.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestDragPastTopAndBottomScrolls(t *testing.T) {
	h := newHarness(t, strings.Repeat("nop ; "+strings.Repeat("c", 150)+"\n", 300))
	e := h.ed
	h.click(2, 5, 0)
	below := f32.Pt(float32(e.size.X-e.mm.w+20), float32(e.size.Y+3*e.lineH))
	for i := 0; i < 6; i++ {
		h.now = time.Unix(100, 0).Add(time.Duration(i) * 50 * time.Millisecond)
		h.router.Queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: below})
		h.frame()
	}
	if e.top < 6 || e.left < 2 {
		t.Fatalf("drag past the bottom right corner: top %d left %d", e.top, e.left)
	}
	lo, hi := e.Selection()
	endLine, _ := e.Buf.LineOf(hi)
	if lo != e.Buf.LineStart(2)+5 || endLine < e.top+e.visLines-2 {
		t.Fatalf("selection %d-%d (line %d) does not follow, top %d", lo, hi, endLine, e.top)
	}
	h.release()
	top := e.top
	h.now = h.now.Add(time.Second)
	h.frame()
	if e.top != top {
		t.Fatal("scrolled after release")
	}
	h.click(e.top+5, 5, 0)
	above := f32.Pt(float32(e.gutterW+40), -float32(e.lineH))
	for i := 0; i < 400 && e.top > 0; i++ {
		h.now = h.now.Add(50 * time.Millisecond)
		h.router.Queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: above})
		h.frame()
	}
	h.release()
	if e.top != 0 {
		t.Fatalf("drag past the top: top %d", e.top)
	}
}

// oneLine is a 1 MB file of a single line of comment-like words, with tabs.
func oneLine() string {
	return "lda #0 ; " + strings.Repeat("word\t12345 ", 1<<20/11)
}

func BenchmarkFrameOneLongLine1MB(b *testing.B) {
	h := newHarness(b, oneLine())
	h.frame()
	h.ed.ScrollCols(100000)
	h.frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.frame()
	}
}

// The drawn slice of a long run covers every visible column, starts and ends
// on character boundaries, and keeps tabs and PETSCII cells whole.
func TestVisibleRunCoversTheView(t *testing.T) {
	h := newHarness(t, "x")
	e := h.ed
	e.Petscii.Mode = pettext.Asm
	line := []byte("\t" + strings.Repeat("ab\t\"{clr}\"é ", 120))
	e.layoutLine(line)
	n := len(line)
	for _, left := range []int{0, 1, 7, 8, 9, 100, 333, 700, 5000} {
		e.left, e.visCols = left, 60
		lo, hi := e.visibleRun(0, n)
		if lo < 0 || hi > n || lo > hi {
			t.Fatalf("left %d: run %d-%d", left, lo, hi)
		}
		if lo > 0 && (e.colOf[lo-1] == e.colOf[lo] || e.colOf[lo] > left) {
			t.Fatalf("left %d: run starts at col %d (byte %d) after %d", left, e.colOf[lo], lo, e.colOf[lo-1])
		}
		if hi < n && (e.colOf[hi-1] == e.colOf[hi] || e.colOf[hi] <= left+60) {
			t.Fatalf("left %d: run ends at col %d, last col %d", left, e.colOf[hi], left+60)
		}
		if e.colOf[n] > left && hi == lo {
			t.Fatalf("left %d: empty run", left)
		}
	}
}

// A frame of a 1 MB single line costs about as much as any other frame: the
// text shaped is only what is in view. The bound is generous (the limit is
// for a slow machine, shaping the whole line took far longer).
func TestFrameOfOneLongLineIsBounded(t *testing.T) {
	h := newHarness(t, oneLine())
	h.frame()
	h.ed.ScrollCols(100000)
	h.frame()
	const frames = 10
	start := time.Now()
	for i := 0; i < frames; i++ {
		h.ed.ScrollCols(3)
		h.frame()
	}
	per := time.Since(start) / frames
	// The text handed to the shaper is a few screens of columns, not 1 MB.
	if max := 4 * h.ed.visCols * h.ed.visLines; h.ed.drawn > max {
		t.Fatalf("%d bytes drawn in a frame, want at most %d", h.ed.drawn, max)
	}
	limit := 100 * time.Millisecond
	if raceEnabled {
		limit *= 10
	}
	if per > limit {
		t.Fatalf("%v per frame on a 1 MB line", per)
	}
}
