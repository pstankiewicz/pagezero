package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/preview"
	"pagezero/internal/syntax"
)

// Pointing at a row of the 6502 panel: the editor lights the C (or
// assembler) line the row came from, and an instruction row shows what it
// costs and, for a call into the cc65 runtime library, what the routine
// does. A click on the row moves the caret to the line (see afterPreview).

// previewTipMaxCols cuts a tooltip line.
const previewTipMaxCols = 140

// previewRowAt is the row of the listing under a pointer position of the
// panel, or -1 (the header, below the rows, the comparison table).
func (p *previewPanel) previewRowAt(pos f32.Point) int {
	if p.cmp || p.rowH == 0 || pos.Y < float32(p.headerH) {
		return -1
	}
	k := (pos.Round().Y - p.headerH) / p.rowH
	row := k + p.top
	if k >= previewRows || row >= p.rows() {
		return -1
	}
	return row
}

// previewBand lights the line of the hovered row in the editor of the
// current document, and clears it where it was lit before.
func (s *state) previewBand() {
	p := &s.prev
	line := 0
	if l := p.listing(); l != nil && p.visible && p.hoverRow >= 0 && p.hoverRow < len(l.Rows) && s.cur != nil {
		if r := &l.Rows[p.hoverRow]; r.Line > 0 && r.File == s.previewEntry(s.cur) && r.File == p.entry {
			line = min(r.Line, s.cur.doc.Buf.Lines())
		}
	}
	if p.bandDoc != nil && (line == 0 || p.bandDoc != s.cur) {
		s.setBand(p.bandDoc, 0)
		p.bandDoc = nil
	}
	if line > 0 {
		s.setBand(s.cur, line)
		p.bandDoc = s.cur
	}
}

// setBand lights a line (0: none) in every view of a document: the main one
// and the views of the other groups that show it.
func (s *state) setBand(od *openDoc, line int) {
	od.ed.Band = line
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od && t.ed != nil {
				t.ed.Band = line
			}
		}
	}
}

// previewTip is the tooltip of an instruction row: what it costs, and the
// runtime routine it calls. Other rows have none.
func (s *state) previewTip(l *preview.Listing, i int) []string {
	if i < 0 || i >= len(l.Rows) || l.Rows[i].Kind != preview.KindInstr {
		return nil
	}
	r := &l.Rows[i]
	sum := preview.SumSpan(l, i, i)
	cycles := strconv.Itoa(sum.MinCycles)
	if sum.MaxCycles > sum.MinCycles {
		cycles += "-" + strconv.Itoa(sum.MaxCycles)
	}
	first := s.tr.TF("preview_tip_cost", map[string]any{"Text": r.Text, "Cycles": cycles, "Bytes": r.Size})
	if r.Note != "" {
		first += " (" + r.Note + ")"
	}
	tip := []string{first}
	if r.Runtime != "" {
		if strings.HasPrefix(r.Text, "JMP") {
			tip = append(tip, s.tr.TF("preview_tip_jump", map[string]any{"Name": r.Runtime}))
		} else {
			tip = append(tip, s.tr.TF("preview_tip_call", map[string]any{"Name": r.Runtime}))
		}
		if base, arg, fam, ok := preview.RuntimeRoutine(r.Runtime); ok {
			if h := s.runtimeText(base, arg, fam); h != "" {
				tip = append(tip, h)
			}
		}
		tip = append(tip, s.tr.T("preview_tip_not_counted"))
	}
	return tip
}

// drawPreviewTip draws the tooltip of the hovered row inside the panel, just
// below the row (above it when there is no room).
func (s *state) drawPreviewTip(gtx layout.Context, size image.Point, l *preview.Listing, pad int) {
	p := &s.prev
	if p.hoverRow < p.top || p.hoverRow >= p.top+previewRows {
		return
	}
	tip := s.previewTip(l, p.hoverRow)
	if len(tip) == 0 {
		return
	}
	cols := 0
	for i, t := range tip {
		if r := []rune(t); len(r) > previewTipMaxCols {
			tip[i] = string(r[:previewTipMaxCols-1]) + "…"
		}
		cols = max(cols, len([]rune(tip[i])))
	}
	w := min((cols+2)*p.cw, size.X)
	h := len(tip)*p.rowH + 4
	rowY := p.headerH + (p.hoverRow-p.top)*p.rowH
	y := rowY + p.rowH
	if y+h > size.Y {
		y = max(rowY-h, 0)
	}
	x := min(max(int(p.hoverPos.X), pad), max(size.X-w, 0))
	st := view.DefaultStyle
	paint.FillShape(gtx.Ops, st.GutterText, clip.Rect{Min: image.Pt(x-1, y-1), Max: image.Pt(x+w+1, y+h+1)}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+h)}.Op())
	for k, t := range tip {
		s.previewTipLine(gtx, x+p.cw, y+2+k*p.rowH, w-p.cw, t, st.Kinds[syntax.Plain])
	}
}

// previewTipLine draws one line of the tooltip.
func (s *state) previewTipLine(gtx layout.Context, x, y, w int, txt string, c color.NRGBA) {
	p := &s.prev
	lb := material.Label(s.th, shellTextSp, txt)
	lb.Color, lb.MaxLines = c, 1
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints.Min, g.Constraints.Max = image.Pt(w, p.rowH), image.Pt(w, p.rowH)
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(w, p.rowH)}.Push(gtx.Ops).Pop()
	lb.Layout(g)
}
