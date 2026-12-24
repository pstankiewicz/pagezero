package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The Music panel draws on a grid of characters. Its buttons, rows and steppers
// use the shared button look (paintBtn) and tooltips, and register their
// zones so the mouse reaches them; every key still works as before.

// hoverAt reports whether the pointer is over r, a rectangle in the body whose
// origin is org in the panel.
func (m *musicUI) hoverAt(r image.Rectangle, org image.Point) bool {
	return m.mouseIn && m.mouse.Sub(org).In(r)
}

// zoneAt is the index of the zone under pos, or -1.
func (m *musicUI) zoneAt(pos image.Point) int {
	for i := len(m.zones) - 1; i >= 0; i-- {
		if pos.In(m.zones[i].r) {
			return i
		}
	}
	return -1
}

// musicSpec is the look of a button of the panel: the small secondary button
// of the SID panel, in the monospaced font.
func (s *state) musicSpec(label string, ic icons.Icon) btnSpec {
	return btnSpec{label: label, icon: ic, variant: kit.Secondary, size: kit.Small, mono: true, textSp: 12}
}

// musicTip shows the tooltip of the control id under the pointer after the
// delay of the shell's buttons.
func (s *state) musicTip(gtx layout.Context, id string, r image.Rectangle, hover bool, name, keys string, above bool) {
	m := &s.mus
	if !hover {
		if m.tipID == id {
			m.tipID = ""
		}
		return
	}
	now := gtx.Now
	if m.tipID != id {
		m.tipID, m.tipSince = id, now
	}
	if wait := tipDelay - now.Sub(m.tipSince); wait > 0 {
		gtx.Execute(op.InvalidateCmd{At: now.Add(wait)})
		return
	}
	s.tooltip(gtx, r, name, keys, above)
}

// musicBtn draws a button at (x, y) of the body (org: where the body is in
// the panel) with a tooltip and the key it has, and returns its right edge.
// A disabled button swallows the click; its tip says why.
func (s *state) musicBtn(gtx layout.Context, org image.Point, id string, x, y int, b btnSpec, tip, keys string, off bool, act func()) int {
	m := &s.mus
	r := image.Rect(x, y+1, x+s.btnW(gtx, b), y+m.rowH-1)
	b.off = off
	hover := m.hoverAt(r, org)
	s.paintBtn(gtx, r, b, hover, false)
	name := b.label
	if name == "" {
		name = tip
	}
	m.semRect(gtx, r, sem{role: roleButton, label: name, disabled: off, desc: tip})
	if off {
		act = func() {}
	}
	m.zones = append(m.zones, zone{r: r.Add(org), act: act})
	s.musicTip(gtx, id, r, hover, tip, keys, y > 3*m.rowH)
	return r.Max.X + m.cw/2
}

// musicIconBtn draws a square icon button of the panel with a tooltip and the
// key it has, and returns its right edge.
func (s *state) musicIconBtn(gtx layout.Context, org image.Point, id string, x, y int, ic icons.Icon, tip, keys string, off bool, act func()) int {
	m := &s.mus
	h := m.rowH - 2
	r := image.Rect(x, y+1, x+h, y+1+h)
	hover := m.hoverAt(r, org)
	l := kit.Look{Variant: kit.Ghost, Size: kit.Small, Hover: hover && !off, Disabled: off}
	fg := kit.PaintButton(gtx.Ops, gtx, r, l)
	sz := min(gtx.Dp(14), h-2)
	icons.Draw(gtx.Ops, ic, image.Rect(r.Min.X+(h-sz)/2, r.Min.Y+(h-sz)/2, r.Min.X+(h-sz)/2+sz, r.Min.Y+(h-sz)/2+sz), fg)
	m.semRect(gtx, r, sem{role: roleButton, label: tip, disabled: off, desc: keys})
	if off {
		act = func() {}
	}
	m.zones = append(m.zones, zone{r: r.Add(org), act: act})
	s.musicTip(gtx, id, r, hover, tip, keys, y > 3*m.rowH)
	return r.Max.X + m.cw/2
}

// musicLabel draws a label of the panel in the UI font, centred in its row;
// the monospaced font stays for the columns of data.
func (s *state) musicLabel(gtx layout.Context, x, y, w int, txt string, c color.NRGBA) {
	if w <= 0 {
		return
	}
	s.drawText(gtx, image.Pt(x, y+s.vcenter(gtx, dockChromeSp, s.mus.rowH)), txt, dockChromeSp, c, w)
}

// musicStepper draws a stepper like the ones of the graphics editors: one
// frame with a minus button, the value in the monospaced font and a plus
// button. step gets -1 or +1. w is the whole width.
func (s *state) musicStepper(gtx layout.Context, org image.Point, id string, x, y, w int, value string, c color.NRGBA, step func(int)) {
	m := &s.mus
	t := tok()
	bw := m.rowH - 2 + gtx.Dp(4)
	r := image.Rect(x, y+1, x+w, y+m.rowH-1)
	rad := gtx.Dp(theme.RadiusButton - 2)
	kit.FillRRect(gtx.Ops, r, rad, t.Border)
	kit.FillRRect(gtx.Ops, r.Inset(1), max(rad-1, 0), t.Base)
	dec := image.Rect(r.Min.X, r.Min.Y, r.Min.X+bw, r.Max.Y)
	inc := image.Rect(r.Max.X-bw, r.Min.Y, r.Max.X, r.Max.Y)
	for i, p := range [2]image.Rectangle{dec, inc} {
		ic, d, name, keys, bid := icons.Minus, -1, s.tr.T("sfx_tip_dec"), "←", "dec"+id
		if i == 1 {
			ic, d, name, keys, bid = icons.Plus, 1, s.tr.T("sfx_tip_inc"), "→", "inc"+id
		}
		hover := m.hoverAt(p, org)
		fg := kit.PaintButton(gtx.Ops, gtx, p.Inset(1), kit.Look{Variant: kit.Ghost, Size: kit.Small, Hover: hover})
		sz := min(gtx.Dp(14), p.Dy()-2)
		cx, cy := (p.Min.X+p.Max.X)/2, (p.Min.Y+p.Max.Y)/2
		icons.Draw(gtx.Ops, ic, image.Rect(cx-sz/2, cy-sz/2, cx-sz/2+sz, cy-sz/2+sz), fg)
		m.semRect(gtx, p, sem{role: roleButton, label: name, desc: keys})
		m.zones = append(m.zones, zone{r: p.Add(org), act: func() { step(d) }})
		s.musicTip(gtx, bid, p, hover, name, keys, y > 3*m.rowH)
	}
	for _, dx := range []int{dec.Max.X, inc.Min.X - 1} {
		m.box(gtx, image.Rect(dx, r.Min.Y+1, dx+1, r.Max.Y-1), t.Border)
	}
	mid := image.Rect(dec.Max.X+1, r.Min.Y, inc.Min.X-1, r.Max.Y)
	vw := s.monoW(gtx, value, 12)
	s.drawTextFont(gtx, image.Pt(mid.Min.X+max((mid.Dx()-vw)/2, 0), y+(m.rowH-s.textH(gtx, 12))/2), value, 12, c, mid.Dx(), true)
}

// stepW is the width of a stepper whose value column is vw wide.
func (m *musicUI) stepW(gtx layout.Context, vw int) int { return vw + 2*(m.rowH-2+gtx.Dp(4)) + 2 }
