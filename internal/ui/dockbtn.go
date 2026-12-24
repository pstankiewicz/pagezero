package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/op"

	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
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
	// icon alone makes a square icon button; tip names it in its tooltip
	// and for a screen reader. An icon with a label is a shell button (icon,
	// label in the proportional font), like the debug bar's.
	icon icons.Icon
	tip  string
	// cmd is the command the button runs: its key shows in the tooltip.
	cmd ide.Command
	// iconOnly draws only the icon of a button that has a label: the label
	// stays its name.
	iconOnly bool
}

// iconLabel reports whether b is a button with both an icon and a label.
func (b dockBtn) iconLabel() bool { return b.icon != icons.None && b.label != "" && !b.iconOnly }

// spec is the shell button spec of b.
func (b dockBtn) spec(pp *dockPainter) btnSpec {
	sp := btnSpec{label: b.label, icon: b.icon, mono: true, textSp: pp.size, size: kit.Small, off: !b.enabled, on: b.on}
	switch {
	case b.iconLabel():
		sp.mono = false
	case b.icon != icons.None:
		sp.label, sp.variant = "", kit.Ghost
	}
	if b.on {
		sp.variant = kit.Toggle
	}
	return sp
}

// dockBtnWidth is the width of b in pixels.
func (s *state) dockBtnWidth(pp *dockPainter, b dockBtn) int {
	switch {
	case b.iconLabel():
		return s.btnW(pp.gtx, b.spec(pp))
	case b.icon != icons.None:
		return s.dockBtnW(pp, "")
	}
	return s.dockBtnW(pp, b.label)
}

// dockBtnW is the width of a button with the label, in pixels.
func (s *state) dockBtnW(pp *dockPainter, label string) int {
	if label == "" {
		return s.dbg.rowH - 2 // an icon button is square
	}
	return s.monoW(pp.gtx, label, pp.size) + 2*pp.gtx.Dp(dockBtnPadDp)
}

// drawDockBtn draws a button one dock row high with its top left at p (in
// the painter's coordinates) and returns its rectangle there.
func (s *state) drawDockBtn(pp *dockPainter, p image.Point, b dockBtn) image.Rectangle {
	d := s.dbg
	w := s.dockBtnWidth(pp, b)
	r := image.Rect(p.X, p.Y+1, p.X+w, p.Y+d.rowH-1)
	d.btnRects = append(d.btnRects, r.Add(pp.org))
	hover := b.enabled && d.mouse.In(r.Add(pp.org))
	s.paintBtn(pp.gtx, r.Add(pp.org), b.spec(pp), hover, false)
	name := b.label
	keys := ""
	if b.cmd != "" && b.enabled {
		keys = s.shortcut(b.cmd)
	}
	if b.tip != "" {
		if b.icon != icons.None && !b.iconLabel() {
			name = b.tip // an icon button has no label: the tip names it
		}
		// A disabled button still shows its tip: it tells why it is off.
		s.dockTipKeys(pp, r.Add(pp.org), d.mouse.In(r.Add(pp.org)), b.tip, keys)
	}
	name = dockBtnA11yName(b, name)
	desc := sem{role: roleButton, label: name, disabled: !b.enabled, selected: b.on}
	if b.enabled && b.act != nil {
		pp.zoneS(r, b.act, desc)
	} else {
		semOnly(pp.gtx, r.Add(pp.org), desc)
	}
	return r
}

// dockBtnA11yName is the accessible name of a dock button: a disabled text
// button carries the reason it is off, so it is not hover only.
func dockBtnA11yName(b dockBtn, name string) string {
	if !b.enabled && b.tip != "" && (b.icon == icons.None || b.iconLabel()) {
		return name + ": " + b.tip
	}
	return name
}

// dockTip shows the tooltip of a dock button the pointer rests on, after
// tipDelay (one frame is asked for when the wait ends).
func (s *state) dockTip(pp *dockPainter, r image.Rectangle, hover bool, tip string) {
	s.dockTipKeys(pp, r, hover, tip, "")
}

// dockTipKeys is dockTip with the key of the command in the tooltip.
func (s *state) dockTipKeys(pp *dockPainter, r image.Rectangle, hover bool, tip, keys string) {
	d := s.dbg
	gtx := pp.gtx
	if !hover {
		if d.tipRect == r {
			d.tipRect = image.Rectangle{}
		}
		return
	}
	if d.tipRect != r {
		d.tipRect, d.tipSince = r, gtx.Now
	}
	if wait := tipDelay - gtx.Now.Sub(d.tipSince); wait > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
		return
	}
	s.tooltip(gtx, r, tip, keys, false)
}

// iconButton draws a square icon button with a tooltip at a character
// column of a row and returns the first free column after it.
func (s *state) iconButton(pp *dockPainter, row, col int, icon icons.Icon, tip string, enabled bool, act func()) int {
	d := s.dbg
	r := s.drawDockBtn(pp, image.Pt(col*d.cw, row*d.rowH), dockBtn{icon: icon, tip: tip, enabled: enabled, act: act})
	return (r.Max.X + pp.gtx.Dp(dockBtnGapDp) + d.cw - 1) / d.cw
}

// button draws a button at a character column of a row and returns the
// first free column after it.
func (s *state) button(pp *dockPainter, row, col int, label string, enabled bool, act func()) int {
	d := s.dbg
	r := s.drawDockBtn(pp, image.Pt(col*d.cw, row*d.rowH), dockBtn{label: label, enabled: enabled, act: act})
	return (r.Max.X + pp.gtx.Dp(dockBtnGapDp) + d.cw - 1) / d.cw
}

// offBtn builds a text button that, when disabled, carries the reason it is
// off as its tip (and so as its accessible name).
func offBtn(label string, enabled bool, reason string, act func()) dockBtn {
	b := dockBtn{label: label, enabled: enabled, act: act}
	if !enabled {
		b.tip = reason
	}
	return b
}

// kitBtn is an offBtn with an icon and the command whose title and key the
// tooltip shows while it is on (a disabled one shows its reason).
func (s *state) kitBtn(icon icons.Icon, label string, cmd ide.Command, enabled bool, reason string, act func()) dockBtn {
	b := offBtn(label, enabled, reason, act)
	b.icon, b.cmd = icon, cmd
	if enabled {
		b.tip = s.cmdTitle(cmd)
	}
	return b
}

// kitButton draws b at a row and column and returns the next column.
func (s *state) kitButton(pp *dockPainter, row, col int, b dockBtn) int {
	d := s.dbg
	r := s.drawDockBtn(pp, image.Pt(col*d.cw, row*d.rowH), b)
	return (r.Max.X + pp.gtx.Dp(dockBtnGapDp) + d.cw - 1) / d.cw
}

// offButton draws an offBtn at a row and column and returns the next column.
func (s *state) offButton(pp *dockPainter, row, col int, label string, enabled bool, reason string, act func()) int {
	d := s.dbg
	r := s.drawDockBtn(pp, image.Pt(col*d.cw, row*d.rowH), offBtn(label, enabled, reason, act))
	return (r.Max.X + pp.gtx.Dp(dockBtnGapDp) + d.cw - 1) / d.cw
}

// captureOffReason says why Capture frame is off: no session, or another
// capture is running ("" when it is on).
func (s *state) captureOffReason(live, busy bool) string {
	switch {
	case !live:
		return s.tr.T("prof_off_nosession")
	case busy:
		return s.tr.T("prof_busy")
	}
	return ""
}

// cancelOffReason says why Cancel is off. other is the text for a running
// capture of the other tab (which this Cancel does not cancel), "" when none
// runs there.
func (s *state) cancelOffReason(live bool, other string) string {
	switch {
	case !live:
		return s.tr.T("prof_off_nosession")
	case other != "":
		return other
	}
	return s.tr.T("off_nothing_running")
}

// buttonRow draws buttons from the left edge of an area w pixels wide and
// wraps them onto further rows when they do not fit. info, when not empty,
// follows the last button, on a row of its own when it does not fit after
// it. It returns the number of rows used (at least 1).
func (s *state) buttonRow(pp *dockPainter, w int, btns []dockBtn, info string, infoC color.NRGBA) int {
	return s.buttonRowTip(pp, w, btns, info, infoC, "")
}

// buttonRowTip is buttonRow whose info carries a tooltip, tip (the raw text
// of an error shown as a sentence); "" for none.
func (s *state) buttonRowTip(pp *dockPainter, w int, btns []dockBtn, info string, infoC color.NRGBA, tip string) int {
	d := s.dbg
	gap := pp.gtx.Dp(dockBtnGapDp)
	x, row := 0, 0
	for _, b := range btns {
		bw := s.dockBtnWidth(pp, b)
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
		s.errTip(pp, image.Rect(x, row*d.rowH, x+min(iw, max(w-x, 0)), (row+1)*d.rowH), info, tip)
	}
	return row + 1
}

// wrapPx breaks a text into lines at spaces so that each line, measured in the
// dock's font, is at most w pixels wide (a word wider than that is cut). The
// glyphs are drawn a little wider than the character width the grid uses, so
// counting characters is not safe.
func (s *state) wrapPx(pp *dockPainter, text string, w int) []string {
	w = max(w-pp.gtx.Dp(2), 1)
	wid := func(t string) int { return s.monoW(pp.gtx, t, pp.size) }
	var out []string
	line := ""
	for _, word := range strings.Fields(text) {
		for wid(word) > w && len([]rune(word)) > 1 {
			if line != "" {
				out, line = append(out, line), ""
			}
			wr := []rune(word)
			k := 1
			for k < len(wr) && wid(string(wr[:k+1])) <= w {
				k++
			}
			out, word = append(out, string(wr[:k])), string(wr[k:])
		}
		switch {
		case line == "":
			line = word
		case wid(line+" "+word) <= w:
			line += " " + word
		default:
			out, line = append(out, line), word
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// hint draws a text wrapped to the area's width on rows from row on and
// returns the number of rows used.
func (s *state) hint(pp *dockPainter, row, w int, text string, c color.NRGBA) int {
	lines := s.wrapPx(pp, text, w)
	for i, l := range lines {
		pp.text(0, (row+i)*s.dbg.rowH, w, l, c)
	}
	return len(lines)
}
