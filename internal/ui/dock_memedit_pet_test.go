package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"pagezero/internal/editor/view"
)

// B37-B1: the three pieces of a PETSCII row around the cursor cell are never
// ellipsised, at the scales where the rounded cell width is under the true
// advance (1.0 and 2.0) and at the others.
func TestMemPETSCIIPiecesNeverTruncate(t *testing.T) {
	r := newDockRig(t, image.Pt(1280, 800))
	s, d := r.s, r.s.dbg
	for _, sc := range []float32{1.0, 1.1, 1.25, 1.33, 1.5, 1.75, 2.0, 2.5} {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: sc, PxPerSp: sc},
			Constraints: layout.Exact(image.Pt(1280, 300))}
		d.metric = unit.Metric{}
		d.measure(gtx, s.th, unit.Sp(12))
		for cur := 0; cur < 16; cur++ {
			for _, c := range []struct {
				n    int
				text string
			}{
				{cur, strings.Repeat("W", cur)},
				{1, "W"},
				{15 - cur, strings.Repeat("W", 15-cur)},
			} {
				if c.n == 0 {
					continue
				}
				w := petPieceW(d.cw, c.n)
				s.th.Shaper.LayoutString(text.Parameters{Font: view.MonoFont, PxPerEm: fixed.I(gtx.Sp(unit.Sp(12))),
					MaxLines: 1, MaxWidth: w, Truncator: "…"}, c.text)
				for {
					g, ok := s.th.Shaper.NextGlyph()
					if !ok {
						break
					}
					if g.Flags&text.FlagTruncator != 0 {
						t.Errorf("scale %v cw %d: piece of %d glyphs (cursor %d) is ellipsised at width %d", sc, d.cw, c.n, cur, w)
						break
					}
				}
			}
		}
	}
}
