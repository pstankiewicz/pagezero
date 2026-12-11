package ui

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/guide"
)

// wrapExact is the former wrapW: it measures the whole line for every word
// it adds (quadratic in the words). wrapW must break where it did.
func (s *state) wrapExact(gtx layout.Context, text string, sp unit.Sp, w, max int) []string {
	var out []string
	cur := ""
	for _, wd := range strings.Fields(text) {
		next := wd
		if cur != "" {
			next = cur + " " + wd
		}
		if cur != "" && s.textW(gtx, next, sp) > w && len(out) < max-1 {
			out = append(out, cur)
			cur = wd
			continue
		}
		cur = next
	}
	if cur != "" || len(out) == 0 {
		out = append(out, cur)
	}
	return out
}

func TestWrapWBreaksLikeMeasuringEachLine(t *testing.T) {
	ids := []string{guide.NextProject, guide.NextCode, guide.NextBuild, guide.NextRun, guide.NextDebug,
		guide.BuildError, guide.RuntimeError, guide.IRQNoAck, guide.SlowLoop}
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
		for _, ppsp := range []float32{1, 2} {
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(2000, 100)), Metric: unit.Metric{PxPerDp: ppsp, PxPerSp: ppsp}}
			texts := []string{"", "word", "  two   words  ", "a\tb\nc"}
			for _, id := range ids {
				texts = append(texts, h.s.guideText(id))
			}
			for _, text := range texts {
				for w := 20; w <= 1600; w += 7 {
					got := h.s.wrapW(gtx, text, menuTextSp, w, 3)
					want := h.s.wrapExact(gtx, text, menuTextSp, w, 3)
					if !slices.Equal(got, want) {
						t.Fatalf("%s x%v w=%d %q:\n got %q\nwant %q", lang, ppsp, w, text, got, want)
					}
				}
			}
		}
	}
}

// TestToastLinesCached checks that a frame with the same toast and width
// does not wrap (or allocate for) the text again.
func TestToastLinesCached(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(800, 100)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	ts := h.s.notify(notice{text: h.s.guideText(guide.NextBuild), sticky: true})
	first, _ := h.s.toastLines(gtx, ts, 400)
	allocs := testing.AllocsPerRun(20, func() {
		h.s.toastLines(gtx, ts, 400)
	})
	if allocs != 0 {
		t.Errorf("%v allocations per frame, want 0", allocs)
	}
	if got, _ := h.s.toastLines(gtx, ts, 400); !slices.Equal(got, first) {
		t.Errorf("cached lines %q, want %q", got, first)
	}
	if narrow, _ := h.s.toastLines(gtx, ts, 200); len(narrow) <= len(first) {
		t.Errorf("narrower toast: %q, wider: %q", narrow, first)
	}
	ts.text = h.s.guideText(guide.BuildError)
	if other, _ := h.s.toastLines(gtx, ts, 400); slices.Equal(other, first) {
		t.Errorf("another text gives the same lines %q", other)
	}
}
