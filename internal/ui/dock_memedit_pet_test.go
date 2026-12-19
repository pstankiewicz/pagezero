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

// Audit 38 A-P1: the glyph of every PETSCII cell is drawn where the click
// zone is: its centre maps to its own cell, and it does not run into the
// next cell by a pixel or more, at every scale.
func TestMemPETSCIIGlyphCentresMapToTheirCells(t *testing.T) {
	r := newDockRig(t, image.Pt(1280, 800))
	s, d := r.s, r.s.dbg
	for _, sc := range []float32{1.0, 1.1, 1.25, 1.33, 1.5, 1.75, 2.0, 2.5, 3.0} {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: sc, PxPerSp: sc},
			Constraints: layout.Exact(image.Pt(1280, 300))}
		d.metric = unit.Metric{}
		d.measure(gtx, s.th, unit.Sp(12))
		s.th.Shaper.LayoutString(text.Parameters{Font: view.MonoFont, PxPerEm: fixed.I(gtx.Sp(unit.Sp(12))),
			MaxLines: 1, MaxWidth: 1 << 20}, strings.Repeat("M", 100))
		var adv float64
		for {
			g, ok := s.th.Shaper.NextGlyph()
			if !ok {
				break
			}
			adv = float64(g.Advance) / 64
			break
		}
		if adv == 0 {
			t.Fatal("no glyph advance")
		}
		for k := 0; k < 16; k++ {
			left := float64(petCellX(0, d.cw, k))
			centre := left + adv/2
			if got := int(centre) / d.cw; got != k {
				t.Errorf("scale %v: the centre of glyph %d is in cell %d", sc, k, got)
			}
			if over := left + adv - float64((k+1)*d.cw); over >= 1 {
				t.Errorf("scale %v: glyph %d runs %.2f px into the next cell", sc, k, over)
			}
		}
	}
}
