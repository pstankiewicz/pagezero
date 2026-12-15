package ui

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// A question with long text keeps all its buttons inside the strip at every
// window width, in English and in Polish: the label wraps and the buttons go
// on rows below it.
func TestAskStripButtonsStayInside(t *testing.T) {
	r := newDebugRig(t)
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		r.s.tr = tr
		info := ide.ReloadInfo{Reason: ide.ReloadWritable, At: 0x0820}
		for _, w := range []int{640, 900, 1280} {
			r.s.askApplyRefused(info)
			a := r.s.gfx.ask
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(w, 400)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
			stacked, pos, h := r.s.askButtonsLayout(gtx, a, gtx.Dp(28))
			if !stacked {
				if w < 1280 {
					t.Errorf("%s %d: long text not stacked", lang, w)
				}
				continue
			}
			if len(pos) != len(a.buttons) {
				t.Fatalf("%s %d: %d positions for %d buttons", lang, w, len(pos), len(a.buttons))
			}
			for i, p := range pos {
				bw := r.s.askBtnW(gtx, a.buttons[i])
				rc := image.Rect(p.X, p.Y, p.X+bw, p.Y+gtx.Dp(28))
				if rc.Min.X < 0 || rc.Max.X > w || rc.Max.Y > h {
					t.Errorf("%s %d: button %d at %v outside strip %dx%d", lang, w, i, rc, w, h)
				}
			}
			// The strip itself lays out at that height without a panic.
			gtx.Constraints = layout.Exact(image.Pt(w, 400))
			if d := r.s.layoutAsk(gtx); d.Size.Y != h {
				t.Errorf("%s %d: strip height %d, want %d", lang, w, d.Size.Y, h)
			}
			r.s.closeAsk()
		}
	}
}
