package view

import (
	"strings"
	"testing"

	"gioui.org/op"

	"gioui.org/io/key"

	"pagezero/internal/c64/pettext"
	"pagezero/internal/c64/pixfont"
)

func TestPixelFontGrid(t *testing.T) {
	h := newHarness(t, "lda #$01 ; ä\nrts\n")
	h.ed.SetPixelFont(true)
	h.frame()
	if h.ed.advance <= 0 || h.ed.advance%(8*64) != 0 {
		t.Fatalf("advance %d is not whole 8 pixel cells", h.ed.advance)
	}
	h.ed.SetPixelFont(false)
	h.frame()
	if h.ed.advance%(8*64) == 0 {
		t.Log("Go Mono advance happens to be a multiple of 8 pixels")
	}
}

func TestPetsciiCellsTakeOneColumn(t *testing.T) {
	h := newHarness(t, `10 print "{clr}{red}a"`+"\n")
	h.ed.SetPetscii(pettext.Basic, "", true, true)
	h.frame()
	w := h.ed.cellCols
	if w < 1 {
		t.Fatal("cell width unknown")
	}
	// 10 print " = 10 bytes, then {clr} is bytes 10..15.
	if got := h.ed.displayCol(10); got != 10 {
		t.Fatalf("col of the first escape = %d", got)
	}
	if got := h.ed.displayCol(15); got != 10+w {
		t.Fatalf("col after {clr} = %d, want %d", got, 10+w)
	}
	if got := h.ed.displayCol(20); got != 10+2*w {
		t.Fatalf("col after {red} = %d, want %d", got, 10+2*w)
	}
	// Off: the escape is plain text again.
	h.ed.SetPetscii(pettext.Basic, "", false, true)
	h.frame()
	if got := h.ed.displayCol(15); got != 15 {
		t.Fatalf("col with cells off = %d", got)
	}
}

func TestPetsciiCaretAndDeleteAreAtomic(t *testing.T) {
	h := newHarness(t, `"{clr}x"`)
	h.ed.SetPetscii(pettext.Basic, "", true, true)
	h.ed.SetCaret(1)
	h.frame()
	h.press(key.NameRightArrow, 0)
	if off := h.ed.CaretOffset(); off != 6 {
		t.Fatalf("right arrow moved to %d, want 6", off)
	}
	h.press(key.NameLeftArrow, 0)
	if off := h.ed.CaretOffset(); off != 1 {
		t.Fatalf("left arrow moved to %d, want 1", off)
	}
	h.press(key.NameRightArrow, 0)
	h.press(key.NameDeleteBackward, 0)
	if got := h.text(); got != `"x"` {
		t.Fatalf("text %q after deleting the escape", got)
	}
}

func TestPetsciiKeys(t *testing.T) {
	h := newHarness(t, `10 print ""`)
	h.ed.SetPetscii(pettext.Basic, "", true, true)
	h.ed.SetPetsciiKeys(true)
	h.ed.SetCaret(10)
	h.frame()
	h.press("3", key.ModCtrl)
	h.press("A", key.ModAlt)
	h.press("A", key.ModAlt|key.ModShift)
	h.press("1", key.ModAlt)
	if got, want := h.text(), `10 print "{red}{CBM-A}{SHIFT-A}{orng}"`; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	// The key that took the text must not type it as well.
	h.router.Queue(key.Event{Name: "B", Modifiers: key.ModAlt, State: key.Press})
	h.router.Queue(key.EditEvent{Text: "∫"})
	h.frame()
	if got := h.text(); got != `10 print "{red}{CBM-A}{SHIFT-A}{orng}{CBM-B}"` {
		t.Fatalf("text %q", got)
	}
	// With the mode off the same keys do nothing special.
	h.ed.SetPetsciiKeys(false)
	h.frame()
	h.press("3", key.ModCtrl)
	if got := h.text(); got != `10 print "{red}{CBM-A}{SHIFT-A}{orng}{CBM-B}"` {
		t.Fatalf("text %q with the mode off", got)
	}
}

func TestInsertPetsciiByLanguage(t *testing.T) {
	h := newHarness(t, `!pet "ab"`)
	h.ed.SetPetscii(pettext.Asm, "acme", true, true)
	h.ed.SetCaret(7)
	h.frame()
	if !h.ed.InsertPetscii(0x93) {
		t.Fatal("acme string insert failed")
	}
	if got := h.text(); got != `!pet "a",$93,"b"` {
		t.Fatalf("text %q", got)
	}
	h2 := newHarness(t, `.text "ab"`)
	h2.ed.SetPetscii(pettext.Asm, "kickass", true, true)
	h2.ed.SetCaret(8)
	h2.frame()
	if h2.ed.InsertPetscii(0x93) {
		t.Fatal("kickass string cannot take a value list")
	}
	h3 := newHarness(t, "x")
	if h3.ed.InsertPetscii(0x93) {
		t.Fatal("a language without PETSCII must refuse")
	}
}

func TestGlyphPathsAreCached(t *testing.T) {
	var ops op.Ops
	r, _ := pixfontGlyph('A')
	if _, ok := glyphPath(&ops, r, 3); !ok {
		t.Fatal("no path for A")
	}
	pathCache.Lock()
	n := len(pathCache.paths)
	pathCache.Unlock()
	for i := 0; i < 10; i++ {
		glyphPath(&ops, r, 3)
	}
	pathCache.Lock()
	m := len(pathCache.paths)
	pathCache.Unlock()
	if n != m {
		t.Fatalf("cache grew from %d to %d on repeated use", n, m)
	}
	if _, ok := glyphPath(&ops, pixfontBlank(), 3); ok {
		t.Fatal("an empty glyph has no path")
	}
}

// BenchmarkPixelFrame lays out a full window of text with the pixel font
// (glyph paths cached) and with Go Mono for comparison.
func BenchmarkPixelFrame(b *testing.B) {
	line := "start   lda     #$01            ; set the border colour of the screen\n"
	src := strings.Repeat(line, 60)
	for _, pix := range []bool{false, true} {
		name := "gomono"
		if pix {
			name = "pixel"
		}
		b.Run(name, func(b *testing.B) {
			h := newHarness(b, src)
			h.size.X, h.size.Y = 1400, 900
			h.ed.SetPixelFont(pix)
			h.frame()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				h.frame()
			}
		})
	}
}

func pixfontGlyph(r rune) (pixfont.Bitmap, bool) { return pixfont.Glyph(r) }
func pixfontBlank() pixfont.Bitmap               { return pixfont.Bitmap{} }
