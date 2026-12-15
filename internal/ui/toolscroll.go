package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/tools"
)

// The scroller tool: the text of a scroller, as screen codes in the syntax
// of the file, with a live preview that scrolls it pixel by pixel in a
// font. The font is a character set of the user's VICE ROM or any charset
// open in the graphics editors, so editing the font (a charset tab) and
// looking at the scroller with it go together.

func (s *state) computeScroller(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err, td.codes, td.font = nil, "", "", false, nil, nil
	if i := f[2].idx - 1; i >= 0 && i < len(td.fonts) {
		td.font = td.fonts[i].Data
	}
	ps, ok1 := f[3].intval(0)
	pe, ok2 := f[4].intval(0)
	sp, ok3 := f[6].intval(2)
	if !ok1 || !ok2 || !ok3 || sp < 1 || sp > 8 {
		td.note, td.err = s.tr.T("scr_bad_number"), true
		return
	}
	td.speed = sp
	spec := tools.TextSpec{Text: f[0].ed.Text(), Screen: true, Lower: f[1].idx == 1,
		PadStart: ps, PadEnd: pe, Terminator: -1}
	preview, err := tools.Convert(spec)
	if err != nil {
		td.note, td.err = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)}), true
		return
	}
	td.codes = preview
	switch f[5].idx {
	case 1:
		spec.Terminator = 0
	case 2:
		spec.Terminator = 0xFF
	case 3:
		spec.Bit7 = true
	}
	b, err := tools.Convert(spec)
	if err != nil {
		td.note, td.err = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)}), true
		return
	}
	vals := make([]int, len(b))
	for i, c := range b {
		vals[i] = int(c)
	}
	td.text = tools.Emit(vals, s.emitOpts(td, f[7], f[8], false, false))
	td.out = strings.Split(strings.TrimRight(td.text, "\n"), "\n")
	td.note = s.tr.TF("txt_count", map[string]any{"N": len(b)})
	if td.font == nil {
		td.note = s.tr.T("scr_no_font_note")
	}
}

// drawScroller draws 40 characters of the text, scrolled left by td.scroll
// pixels, in the font; it asks for the next frame, so the scroll runs only
// while the dialog is open.
func (s *state) drawScroller(gtx layout.Context, td *toolDlg, r image.Rectangle) {
	fill(gtx, r, tok().Base)
	outline(gtx, r, tok().Border)
	if len(td.codes) == 0 || len(td.font) < 8 {
		return
	}
	sc := max(r.Dy()/8, 1)
	cl := clip.Rect(r).Push(gtx.Ops)
	defer cl.Pop()
	total := len(td.codes) * 8
	td.scroll = (td.scroll + td.speed) % total
	pal := s.palette()
	fg := paletteColour(pal, 14)
	for px := 0; px < r.Dx()/sc+8; {
		pos := (td.scroll + px) % total
		ch := td.codes[pos/8]
		col := pos % 8
		for row := range 8 {
			i := int(ch)*8 + row
			if i < len(td.font) && td.font[i]>>(7-uint(col))&1 == 1 {
				x := r.Min.X + px*sc
				fill(gtx, image.Rect(x, r.Min.Y+row*sc, x+sc, r.Min.Y+(row+1)*sc), fg)
			}
		}
		px++
	}
	gtx.Execute(op.InvalidateCmd{})
}
