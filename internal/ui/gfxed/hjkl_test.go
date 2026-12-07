package gfxed

import (
	"image"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/gfx"
)

// h, j, k and l move only when the Vim mode asks for them.
func TestHJKLMovesTheCharacter(t *testing.T) {
	h := newCharsetHarness(t, false)
	h.click(h.ed.SheetRect().Min.Add(image.Pt(1, 1))) // focus, character 0
	h.key("L", 0)
	if got := h.ed.CurrentChar(); got != 0 {
		t.Fatalf("l moved without the Vim mode: %d", got)
	}
	h.ed.HJKL = true
	h.settle()
	for _, c := range []struct {
		k    key.Name
		want int
	}{{"L", 1}, {"L", 2}, {"J", 18}, {"K", 2}, {"H", 1}, {"H", 0}, {"H", 0}, {"K", 0}} {
		h.key(c.k, 0)
		if got := h.ed.CurrentChar(); got != c.want {
			t.Fatalf("after %s: character %d, want %d", c.k, got, c.want)
		}
	}
}

func TestHJKLMovesTheSprite(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(4))
	h.ed.HJKL = true
	h.ed.moveHJKL("L")
	h.ed.moveHJKL("J")
	if got := h.ed.CurrentSprite(); got != 2 {
		t.Fatalf("sprite %d, want 2", got)
	}
	h.ed.moveHJKL("H")
	h.ed.moveHJKL("K")
	h.ed.moveHJKL("K")
	if got := h.ed.CurrentSprite(); got != 0 {
		t.Fatalf("sprite %d, want 0", got)
	}
}
