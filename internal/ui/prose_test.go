package ui

import (
	"image"
	"reflect"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/encyclopedia"
)

func TestMDSpansInlineCode(t *testing.T) {
	got := mdSpans("Write **to** `$d020` and `sta` here")
	want := []encyclopedia.Span{{Text: "Write to "}, {Text: "$d020", Code: true}, {Text: " and "}, {Text: "sta", Code: true}, {Text: " here"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// Prose is wrapped by its measured width in the proportional font; code
// lines and tables stay monospaced; inline code is a code run.
func TestProseRowsFonts(t *testing.T) {
	h := quietHarness(t)
	s := h.s
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(800, 600)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	md := "**Border colour**\nThe border takes the colour in `$d020` while the raster beam draws the border of the screen, every line.\n\n    lda #2\n    sta $d020\n\n| Bits | Name |\n| --- | --- |\n| 3-0 | COLOR |\n\n> a quote"
	width := 260
	rows := s.mdRows(gtx, md, width, 100)
	kinds := map[encRowKind]int{}
	code, bold, accent := false, false, false
	for _, r := range rows {
		kinds[r.kind]++
		for _, sg := range r.segs {
			if r.kind == encText && sg.code && sg.text == "$d020" {
				code = true
				if sg.end-sg.col != s.monoW(gtx, "$d020", codeSp) {
					t.Errorf("inline code measured %d, mono %d", sg.end-sg.col, s.monoW(gtx, "$d020", codeSp))
				}
			}
			if r.kind == encText && sg.end > width {
				t.Errorf("prose row past the width: %+v", r.segs)
			}
		}
		bold = bold || r.bold
		accent = accent || r.accent
	}
	if kinds[encCode] != 2 || kinds[encTable] < 2 || kinds[encText] < 4 || !code || !bold || !accent {
		t.Fatalf("kinds %v code %v bold %v accent %v", kinds, code, bold, accent)
	}
	// Prose is measured in the proportional font, code in the mono font.
	m := s.proseMeasure(gtx, false)
	if m("iiiiiiii", false) >= m("iiiiiiii", true) {
		t.Errorf("prose %d is not narrower than mono %d for i's", m("iiiiiiii", false), m("iiiiiiii", true))
	}
	// Drawing returns the measured widths.
	if w := s.drawProseSeg(gtx, 0, 0, 20, encSeg{text: "$d020", code: true}, false, false, tok().Text, 0); w != s.monoW(gtx, "$d020", codeSp) {
		t.Errorf("code drawn %d wide", w)
	}
	if w := s.drawProseSeg(gtx, 0, 0, 20, encSeg{text: "border"}, false, false, tok().Text, 0); w != s.textW(gtx, "border", proseSp) {
		t.Errorf("prose drawn %d wide, measured %d", w, s.textW(gtx, "border", proseSp))
	}
}

// The help panel of a memory cell: prose rows and the bit table.
func TestHelpPanelProse(t *testing.T) {
	h := memProject(t, "pl", map[string]string{"main.asm": memAsm}, "main.asm")
	h.at("$d020")
	h.press(key.NameF1, 0)
	h.frame()
	var text, table bool
	for _, r := range h.s.help.lines {
		text = text || r.kind == encText && len(r.segs) > 0
		table = table || r.kind == encTable
	}
	if !text || !table {
		t.Fatalf("text %v table %v in %d rows", text, table, len(h.s.help.lines))
	}
}
