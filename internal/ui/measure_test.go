package ui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/guide"
)

// labelWidth is how textW measured before: a whole label laid out.
func labelWidth(gtx layout.Context, th *material.Theme, txt string, size unit.Sp) int {
	lb := material.Label(th, size, txt)
	lb.MaxLines = 1
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := lb.Layout(g)
	m.Stop()
	return d.Size.X
}

// TestMeasureLineIsLabelWidth checks that measuring by shaping alone gives
// the width of the label, for the texts the shell measures.
func TestMeasureLineIsLabelWidth(t *testing.T) {
	ids := []string{guide.NextProject, guide.NextBuild, guide.BuildError, guide.SlowLoop}
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
		texts := []string{"", " ", "x", "a b", "ab", "  lead and trail  ", "Zażółć gęślą jaźń", "tab\there", "two\nlines", "ﬁ ligature", "→ ✓ …"}
		for _, id := range ids {
			texts = append(texts, h.s.guideText(id), h.s.tr.T("guide_never"))
		}
		for _, k := range []string{"menu_file", "menu_edit", "menu_build", "menu_help"} {
			texts = append(texts, h.s.tr.T(k))
		}
		for _, ppsp := range []float32{1, 1.5, 2} {
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: ppsp, PxPerSp: ppsp}}
			for _, size := range []unit.Sp{menuTextSp, 11, 14} {
				for _, txt := range texts {
					if got, want := measureLine(gtx, h.s.th, txt, size), labelWidth(gtx, h.s.th, txt, size); got != want {
						t.Errorf("%s x%v %v %q: %d, label %d", lang, ppsp, size, txt, got, want)
					}
				}
			}
		}
	}
}
