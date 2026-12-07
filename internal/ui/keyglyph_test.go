package ui

import (
	"testing"

	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	"pagezero/internal/ide"
)

func shapeIDs(sh *text.Shaper, s string) []text.GlyphID {
	sh.LayoutString(text.Parameters{PxPerEm: fixed.I(13), MaxWidth: 10000}, s)
	var ids []text.GlyphID
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			return ids
		}
		ids = append(ids, g.ID)
	}
}

// Every rune FormatKey writes on macOS is drawn from a font of the UI
// collection, not as the missing-glyph box, and each has its own shape.
func TestKeyGlyphsAreInTheFontCollection(t *testing.T) {
	sh := text.NewShaper(text.NoSystemFonts(), text.WithCollection(textFaces()))
	missing := shapeIDs(sh, "")
	if len(missing) != 1 {
		t.Fatalf("shaping a missing rune gave %d glyphs", len(missing))
	}
	seen := map[text.GlyphID]rune{}
	for _, r := range ide.KeyGlyphs {
		ids := shapeIDs(sh, string(r))
		if len(ids) != 1 {
			t.Fatalf("U+%04X shaped to %d glyphs", r, len(ids))
		}
		if ids[0] == missing[0] {
			t.Errorf("U+%04X is drawn as the missing-glyph box", r)
		}
		if o, dup := seen[ids[0]]; dup {
			t.Errorf("U+%04X and U+%04X share a glyph", r, o)
		}
		seen[ids[0]] = r
	}
}

// Ordinary text is still drawn by the Go fonts: the symbol font only adds.
func TestSymbolFontDoesNotChangeText(t *testing.T) {
	all := textFaces()
	a := text.NewShaper(text.NoSystemFonts(), text.WithCollection(all))
	b := text.NewShaper(text.NoSystemFonts(), text.WithCollection(all[:len(all)-1]))
	const s = "File Edit Ctrl+Shift+P"
	ia, ib := shapeIDs(a, s), shapeIDs(b, s)
	if len(ia) != len(ib) {
		t.Fatal("different glyph counts")
	}
	for i := range ia {
		if ia[i] != ib[i] {
			t.Fatalf("glyph %d differs", i)
		}
	}
}
