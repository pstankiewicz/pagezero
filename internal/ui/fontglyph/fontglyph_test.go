package fontglyph

import (
	"testing"

	"golang.org/x/image/font/sfnt"

	"pagezero/internal/ide"
)

func TestEveryKeyGlyphIsInTheFont(t *testing.T) {
	f, err := sfnt.Parse(ttf)
	if err != nil {
		t.Fatal(err)
	}
	var b sfnt.Buffer
	for _, r := range ide.KeyGlyphs {
		g, err := f.GlyphIndex(&b, r)
		if err != nil || g == 0 {
			t.Errorf("U+%04X is not in glyphs.ttf", r)
		}
	}
	if len(Faces()) == 0 {
		t.Error("no faces")
	}
}
