package ui

import (
	"image"
	"testing"

	"pagezero/internal/ui/kit"
)

// A single-line field draws its line of text, and so its caret, in the
// vertical middle of the field, at every scale (the text sat in the top part
// of the field before).
func TestSingleLineFieldsCentred(t *testing.T) {
	type pair struct{ field, line image.Rectangle }
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		h := ringHarness(t)
		h.scale = scale
		h.size = image.Pt(int(900*scale), int(700*scale))
		var got []pair
		kit.LineBoxSpy = func(f, l image.Rectangle) { got = append(got, pair{f, l}) }
		t.Cleanup(func() { kit.LineBoxSpy = nil })
		for name, open := range map[string]func(){
			"find":       func() { h.s.openFind(true, false) },
			"palette":    func() { h.s.openPalette(palFiles) },
			"newproject": func() { h.s.openNewProject() },
		} {
			h.s.closeFind()
			h.s.pal.open = false
			h.s.np.open = false
			open()
			got = nil
			h.frame()
			h.frame()
			if len(got) == 0 {
				t.Errorf("scale %v, %s: no single-line field was drawn", scale, name)
			}
			for _, p := range got {
				if p.line.Dy() <= 0 || p.line.Dy() > p.field.Dy() {
					t.Errorf("scale %v, %s: line %v does not fit field %v", scale, name, p.line, p.field)
				}
				if d := p.line.Min.Y - p.field.Min.Y - (p.field.Max.Y - p.line.Max.Y); d < -1 || d > 1 {
					t.Errorf("scale %v, %s: line %v is %d px off the middle of field %v", scale, name, p.line, d/2, p.field)
				}
			}
		}
	}
}
