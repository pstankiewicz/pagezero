package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/encyclopedia"
	"pagezero/internal/langedit"
	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"
)

// Prose is text people read: the tutorial, the help panel, encyclopedia
// articles, the descriptions of the examples, dialogs and empty states. It
// is set in the UI's proportional font with room between the lines and
// wrapped by its measured width. What is code stays monospaced: code
// blocks, tables of bits and registers, and inline code spans (`code` in
// the help and tutorial texts, the code spans of the encyclopedia), which
// get a subtle background.

// Sizes of prose.
var (
	proseSp = unit.Sp(13)
	codeSp  = unit.Sp(12) // code in prose and code blocks
)

// proseLineDp is the height of a line of prose.
const proseLineDp unit.Dp = 20

// proseMeasure returns the width of a run in its font: code in the editor's
// monospaced font, the rest proportional (bold when bold is set).
func (s *state) proseMeasure(gtx layout.Context, bold bool) func(text string, code bool) int {
	return func(t string, code bool) int {
		switch {
		case code:
			return s.monoW(gtx, t, codeSp)
		case bold:
			return s.boldW(gtx, t, proseSp)
		}
		return s.textW(gtx, t, proseSp)
	}
}

// boldW measures a text on one line in the bold UI font, in pixels.
func (s *state) boldW(gtx layout.Context, txt string, size unit.Sp) int {
	k := textKey{txt, size, gtx.Metric.PxPerSp, false}
	k.s = "\x00b" + txt // the cache shares textW's map
	if w, ok := s.wcache[k]; ok {
		return w
	}
	if s.wcache == nil || len(s.wcache) > 4000 {
		s.wcache = map[textKey]int{}
	}
	w := measureLineFont(gtx, s.th, font.Font{Typeface: s.th.Face, Weight: font.Bold}, txt, size)
	s.wcache[k] = w
	return w
}

// mdSpans splits a line of the markdown subset into spans: `code` becomes a
// code span, ** marks are dropped.
func mdSpans(line string) []encyclopedia.Span {
	line = strings.ReplaceAll(line, "**", "")
	var out []encyclopedia.Span
	code := false
	for {
		i := strings.IndexByte(line, '`')
		if i < 0 {
			break
		}
		if i > 0 {
			out = append(out, encyclopedia.Span{Text: line[:i], Code: code})
		}
		code, line = !code, line[i+1:]
	}
	if line != "" {
		out = append(out, encyclopedia.Span{Text: line, Code: code})
	}
	return out
}

// mdRows lays out text in the markdown subset of the hovers for a width in
// pixels: paragraphs of prose wrapped by their measured width, code lines
// (indented by four spaces) and tables in monospace, a blank row between
// paragraphs, lines that start with ** bold and lines that start with >
// in the accent colour. At most max rows are made.
func (s *state) mdRows(gtx layout.Context, md string, width, max int) []encRow {
	var rows []encRow
	lines := strings.Split(md, "\n")
	for i := 0; i < len(lines) && len(rows) < max; i++ {
		r := strings.TrimRight(lines[i], "\r")
		switch {
		case strings.HasPrefix(r, "|"):
			j := i
			for j < len(lines) && strings.HasPrefix(lines[j], "|") {
				j++
			}
			cols := s.monoCols(gtx, width)
			for _, l := range (langedit.Hover{Markdown: strings.Join(lines[i:j], "\n")}).WrappedLines(cols, max) {
				rows = append(rows, encRow{kind: encTable, segs: []encSeg{{text: l.Text, code: true}}, bold: l.Bold})
			}
			i = j - 1
		case strings.HasPrefix(r, "    ") || strings.HasPrefix(r, "\t"):
			t := strings.ReplaceAll(strings.TrimPrefix(r, "    "), "\t", "    ")
			rows = append(rows, encRow{kind: encCode, segs: []encSeg{{text: t, code: true}}})
		case strings.TrimSpace(r) == "":
			if n := len(rows); n > 0 && !(rows[n-1].kind == encText && len(rows[n-1].segs) == 0) {
				rows = append(rows, encRow{})
			}
		default:
			bold := strings.HasPrefix(r, "**")
			accent := strings.HasPrefix(r, ">")
			prefix := ""
			if strings.HasPrefix(r, "- ") || strings.HasPrefix(r, "• ") {
				prefix, r = "• ", strings.TrimLeft(r[strings.IndexByte(r, ' ')+1:], " ")
			}
			for _, l := range wrapSpans(mdSpans(r), width, 0, prefix, s.proseMeasure(gtx, bold)) {
				rows = append(rows, encRow{segs: l, bold: bold, accent: accent})
			}
		}
	}
	if len(rows) > max {
		rows = rows[:max]
	}
	return rows
}

// monoCols is how many monospaced characters of code fit in w pixels.
func (s *state) monoCols(gtx layout.Context, w int) int {
	cw := s.monoW(gtx, strings.Repeat("M", 50), codeSp)
	return max(w*50/max(cw, 1), 20)
}

// drawSeg draws a run of a row at (x, y) in a line h high and returns its
// width: prose in the proportional font, code monospaced on a subtle
// background (unless the whole row is code, which has its own).
func (s *state) drawProseSeg(gtx layout.Context, x, y, h int, sg encSeg, bold, codeRow bool, c color.NRGBA, maxW int) int {
	if sg.text == "" {
		return 0
	}
	if sg.code {
		w := s.monoW(gtx, sg.text, codeSp)
		if !codeRow && strings.TrimSpace(sg.text) != "" {
			pad := gtx.Dp(2)
			bg := image.Rect(x-pad, y+gtx.Dp(2), x+w+pad, y+h-gtx.Dp(2))
			kit.FillRRect(gtx.Ops, bg, gtx.Dp(theme.RadiusSmall), tok().Hover)
		}
		s.drawRunFont(gtx, image.Pt(x, y+s.vcenter(gtx, codeSp, h)), sg.text, codeSp, c, maxW, view.MonoFont)
		return w
	}
	f := font.Font{Typeface: s.th.Face}
	if bold {
		f.Weight = font.Bold
	}
	return s.drawRunFont(gtx, image.Pt(x, y+s.vcenter(gtx, proseSp, h)), sg.text, proseSp, c, maxW, f)
}

// drawRunFont draws one line of text in the font f with its top left at p,
// clipped to maxW pixels (none when maxW <= 0).
func (s *state) drawRunFont(gtx layout.Context, p image.Point, txt string, size unit.Sp, c color.NRGBA, maxW int, f font.Font) int {
	if textSpy != nil {
		textSpy(txt)
	}
	lb := material.Label(s.th, size, txt)
	lb.Color, lb.MaxLines, lb.Font = c, 1, f
	g := gtx
	g.Constraints.Min = image.Point{}
	box := image.Pt(maxW, s.lineBox(gtx, size))
	if maxW <= 0 {
		box.X = measureLineFont(gtx, s.th, f, txt, size) + 2
	}
	g.Constraints.Max = box
	defer op.Offset(p).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: box}.Push(gtx.Ops).Pop()
	return lb.Layout(g).Size.X
}

// drawProseRow draws a row of mdRows at (x, y), at most w wide, in a line
// h high.
func (s *state) drawProseRow(gtx layout.Context, x, y, w, h int, row encRow, c color.NRGBA) {
	switch row.kind {
	case encCode:
		fill(gtx, image.Rect(x-gtx.Dp(4), y, x+w, y+h), tok().Hover)
	}
	if row.accent {
		c = tok().Accent
	}
	for _, sg := range row.segs {
		s.drawProseSeg(gtx, x+sg.col, y, h, sg, row.bold, row.kind == encCode || row.kind == encTable, c, max(x+w-(x+sg.col), 1))
	}
}
