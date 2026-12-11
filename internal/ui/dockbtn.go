package ui

import (
	"image"
	"image/color"
	"pagezero/internal/ui/kit"
)

// The buttons of the dock's tabs. They are the shell's buttons (paintBtn),
// small and with the dock's monospaced label, as wide as their label really is: the dock's monospaced glyphs are not a
// whole number of pixels wide, so a label is a little wider than its length
// times the character width, and buttons placed by character columns alone
// ran into each other.

// dockBtnPadDp is the space left and right of a button's label; dockBtnGapDp
// the space between two buttons.
const (
	dockBtnPadDp = 6
	dockBtnGapDp = 4
)

// dockBtn is a button of a tab's button row.
type dockBtn struct {
	label   string
	enabled bool
	on      bool // a toggle that is on: drawn as the primary button
	act     func()
}

// dockBtnW is the width of a button with the label, in pixels.
func (s *state) dockBtnW(pp *dockPainter, label string) int {
	return s.monoW(pp.gtx, label, pp.size) + 2*pp.gtx.Dp(dockBtnPadDp)
}

// drawDockBtn draws a button one dock row high with its top left at p (in
// the painter's coordinates) and returns its rectangle there.
func (s *state) drawDockBtn(pp *dockPainter, p image.Point, b dockBtn) image.Rectangle {
	d := s.dbg
	w := s.dockBtnW(pp, b.label)
	r := image.Rect(p.X, p.Y+1, p.X+w, p.Y+d.rowH-1)
	d.btnRects = append(d.btnRects, r.Add(pp.org))
	hover := b.enabled && d.mouse.In(r.Add(pp.org))
	spec := btnSpec{label: b.label, mono: true, textSp: pp.size, size: kit.Small, off: !b.enabled, on: b.on}
	if b.on {
		spec.variant = kit.Toggle
	}
	s.paintBtn(pp.gtx, r.Add(pp.org), spec, hover, false)
	desc := sem{role: roleButton, label: b.label, disabled: !b.enabled, selected: b.on}
	if b.enabled && b.act != nil {
		pp.zoneS(r, b.act, desc)
	} else {
		semOnly(pp.gtx, r.Add(pp.org), desc)
	}
	return r
}

// button draws a button at a character column of a row and returns the
// first free column after it.
func (s *state) button(pp *dockPainter, row, col int, label string, enabled bool, act func()) int {
	d := s.dbg
	r := s.drawDockBtn(pp, image.Pt(col*d.cw, row*d.rowH), dockBtn{label: label, enabled: enabled, act: act})
	return (r.Max.X + pp.gtx.Dp(dockBtnGapDp) + d.cw - 1) / d.cw
}

// buttonRow draws buttons from the left edge of an area w pixels wide and
// wraps them onto further rows when they do not fit. info, when not empty,
// follows the last button, on a row of its own when it does not fit after
// it. It returns the number of rows used (at least 1).
func (s *state) buttonRow(pp *dockPainter, w int, btns []dockBtn, info string, infoC color.NRGBA) int {
	d := s.dbg
	gap := pp.gtx.Dp(dockBtnGapDp)
	x, row := 0, 0
	for _, b := range btns {
		bw := s.dockBtnW(pp, b.label)
		if x > 0 && x+bw > w {
			x, row = 0, row+1
		}
		s.drawDockBtn(pp, image.Pt(x, row*d.rowH), b)
		x += bw + gap
	}
	if info != "" {
		iw := s.monoW(pp.gtx, info, pp.size)
		if x > 0 && x+gap+iw > w {
			x, row = 0, row+1
		} else if x > 0 {
			x += gap
		}
		pp.text(x, row*d.rowH, max(w-x, 0), info, infoC)
	}
	return row + 1
}
