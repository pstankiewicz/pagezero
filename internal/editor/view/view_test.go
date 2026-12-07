package view

import (
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/lang/asm"
	"pagezero/internal/syntax"
)

var screenshot = flag.String("screenshot", "", "write the rendered editor to this PNG file")

// harness runs an editor in an input router without a window.
type harness struct {
	t      testing.TB
	ed     *Editor
	router input.Router
	ops    op.Ops
	size   image.Point
	scale  float32 // pixels per dp and sp; 0 means 1
	now    time.Time
}

func newHarness(t testing.TB, src string) *harness {
	shaper := text.NewShaper(text.NoSystemFonts(), text.WithCollection(append(gofont.Regular(), MonoFaces()...)))
	buf := buffer.New([]byte(src))
	h := &harness{t: t, size: image.Pt(800, 400)}
	h.ed = New(buf, syntax.NewHighlighter(asm.Lexer{}), shaper)
	h.focus()
	return h
}

func (h *harness) frame() {
	h.ops.Reset()
	gtx := layout.Context{
		Ops:         &h.ops,
		Constraints: layout.Exact(h.size),
		Metric:      unit.Metric{PxPerDp: max(h.scale, 1), PxPerSp: max(h.scale, 1)},
		Now:         h.clock(),
		Source:      h.router.Source(),
	}
	h.ed.Layout(gtx)
	h.router.Frame(&h.ops)
}

// clock is the time of the frames: fixed unless a test moves h.now.
func (h *harness) clock() time.Time {
	if h.now.IsZero() {
		return time.Unix(0, 0)
	}
	return h.now
}

func (h *harness) focus() {
	h.ops.Reset()
	gtx := layout.Context{Ops: &h.ops, Constraints: layout.Exact(h.size), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: h.router.Source()}
	h.ed.Focus(gtx)
	h.ed.Layout(gtx)
	h.router.Frame(&h.ops)
	h.frame()
}

func (h *harness) press(name key.Name, mods key.Modifiers) {
	h.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	h.frame()
}

func (h *harness) typeText(s string) {
	h.router.Queue(key.EditEvent{Text: s})
	h.frame()
}

func (h *harness) text() string { return string(h.ed.Buf.Bytes()) }

func TestTypingAndUndo(t *testing.T) {
	h := newHarness(t, "lda #0\nrts")
	if !h.ed.focused {
		t.Fatal("editor not focused")
	}
	h.press(key.NameEnd, 0)
	h.typeText("1")
	h.press(key.NameReturn, 0)
	h.typeText("sta $d020")
	if got, want := h.text(), "lda #01\nsta $d020\nrts"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	h.press("Z", key.ModShortcut)
	if got, want := h.text(), "lda #01\n\nrts"; got != want {
		t.Fatalf("after undo %q, want %q", got, want)
	}
	h.press("Z", key.ModShortcut|key.ModShift)
	if got, want := h.text(), "lda #01\nsta $d020\nrts"; got != want {
		t.Fatalf("after redo %q, want %q", got, want)
	}
}

func TestAutoIndentAndHome(t *testing.T) {
	h := newHarness(t, "\tlda #0")
	h.press(key.NameEnd, 0)
	h.press(key.NameReturn, 0)
	h.typeText("rts")
	if got, want := h.text(), "\tlda #0\n\trts"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	h.press(key.NameHome, 0) // to the indent
	if _, col := h.ed.Caret(); col != 1 {
		t.Fatalf("Home: col %d, want 1", col)
	}
	h.press(key.NameHome, 0) // to column 0
	if _, col := h.ed.Caret(); col != 0 {
		t.Fatalf("second Home: col %d, want 0", col)
	}
}

func TestSelectionAndDelete(t *testing.T) {
	h := newHarness(t, "abc def\nghi")
	h.press(key.NameRightArrow, key.ModShift)
	h.press(key.NameRightArrow, key.ModShift)
	if s, e := h.ed.Selection(); s != 0 || e != 2 {
		t.Fatalf("selection %d-%d", s, e)
	}
	h.press(key.NameDeleteBackward, 0)
	if got := h.text(); got != "c def\nghi" {
		t.Fatalf("text %q", got)
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameEnd, key.ModShortcut)
	h.press(key.NameDeleteBackward, 0)
	if got := h.text(); got != "c def\ngh" {
		t.Fatalf("text %q", got)
	}
}

func TestUpDownKeepsColumnAcrossTabs(t *testing.T) {
	h := newHarness(t, "\tx\n12345678901\n\ty")
	h.press(key.NameEnd, 0) // display column 9 after the tab and x
	h.press(key.NameDownArrow, 0)
	if _, col := h.ed.Caret(); col != 9 {
		t.Fatalf("down: col %d, want 9", col)
	}
	h.press(key.NameDownArrow, 0)
	if _, col := h.ed.Caret(); col != 2 {
		t.Fatalf("down again: col %d, want 2 (end of short line)", col)
	}
}

func TestSaveEvent(t *testing.T) {
	h := newHarness(t, "x")
	h.press("S", key.ModShortcut)
	ev := h.ed.Events()
	if len(ev) != 1 {
		t.Fatalf("events %v", ev)
	}
	if _, ok := ev[0].(SaveEvent); !ok {
		t.Fatalf("event %T", ev[0])
	}
}

func TestLayoutLine(t *testing.T) {
	e := &Editor{TabWidth: 8}
	e.layoutLine([]byte("a\tb\xffé\x01"))
	if got := string(e.disp); got != "a       b�é·" {
		t.Errorf("disp %q", got)
	}
	// Columns: a=0, tab=1, b=8, \xff=9, é (2 bytes)=10, \x01=11, end=12.
	want := []int{0, 1, 8, 9, 10, 10, 11, 12}
	if !slicesEqual(e.colOf, want) {
		t.Errorf("colOf %v, want %v", e.colOf, want)
	}
	if got := e.offsetAtCol(5); got != 1 {
		t.Errorf("offsetAtCol(5) = %d, want 1 (inside the tab)", got)
	}
	if got := e.offsetAtCol(11); got != 6 {
		t.Errorf("offsetAtCol(11) = %d, want 6", got)
	}
}

func slicesEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestRender draws the editor without a window. It needs a GPU context;
// where none exists the test is skipped.
func TestRender(t *testing.T) {
	src := strings.Join([]string{
		"; PageZero render test",
		"*       = $0801",
		"        !byte $0c,$08,$0a,$00,$9e  ; SYS 2064",
		"start   lda #$00",
		"        sta $d020",
		"loop:   inc $d021",
		"        jmp loop",
		`        !text "hello"`,
	}, "\n")
	h := newHarness(t, src)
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
	// The opcode colour must appear: highlighting reached the screen.
	want := DefaultStyle.Kinds[syntax.Opcode]
	found := false
	for i := 0; i+3 < len(img.Pix) && !found; i += 4 {
		p := img.Pix[i : i+3]
		found = absDiff(p[0], want.R) < 24 && absDiff(p[1], want.G) < 24 && absDiff(p[2], want.B) < 24
	}
	if !found {
		t.Error("no opcode-coloured pixels in the rendered editor")
	}
	if *screenshot != "" {
		if err := os.MkdirAll(filepath.Dir(*screenshot), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(*screenshot)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// A caret set before the first layout (opening a file at an error) must be
// scrolled into view once the size is known.
func TestSetCaretBeforeFirstLayoutReveals(t *testing.T) {
	src := strings.Repeat("nop\n", 300)
	shaper := text.NewShaper(text.NoSystemFonts(), text.WithCollection(append(gofont.Regular(), MonoFaces()...)))
	h := &harness{t: t, size: image.Pt(800, 400)}
	h.ed = New(buffer.New([]byte(src)), syntax.NewHighlighter(asm.Lexer{}), shaper)
	h.ed.SetCaret(h.ed.Buf.LineStart(200))
	h.frame()
	if h.ed.top > 200 || h.ed.top+h.ed.visLines <= 200 {
		t.Fatalf("line 200 is not visible: top %d, %d lines", h.ed.top, h.ed.visLines)
	}
}
