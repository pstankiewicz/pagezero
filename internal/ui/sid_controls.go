package ui

import (
	"image"
	"unicode/utf8"

	"gioui.org/op"

	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The controls of the SID panel beyond its plain buttons: segmented
// controls (one choice of a few), icon buttons with tooltips, and the cards
// the player's sections sit in. They draw on the panel's grid of characters
// and register sidCtls, so the mouse and the keyboard reach them as before.

// sidSeg is one part of a segmented control.
type sidSeg struct {
	id, label string
	on        bool
	act       func()
}

// hoverAt reports whether the pointer is over r (body coordinates).
func (p *sidPainter) hoverAt(r image.Rectangle) bool {
	return p.u.mouseIn && p.u.mouse.Sub(p.off).In(r)
}

// seg draws a segmented control at (x, y) with parts as wide as the longest
// label and returns its right edge.
func (p *sidPainter) seg(x, y int, parts []sidSeg) int {
	cw := p.u.cw
	n := 0
	for _, s := range parts {
		n = max(n, utf8.RuneCountInString(s.label))
	}
	pw := (n + 2) * cw
	r := image.Rect(x, y+1, x+pw*len(parts), y+p.u.rowH-1)
	u := p.u
	u.segR, u.segL, u.segF = u.segR[:0], u.segL[:0], u.segF[:0]
	for i, s := range parts {
		pr := image.Rect(x+i*pw, r.Min.Y, x+(i+1)*pw, r.Max.Y)
		u.segR = append(u.segR, pr)
		u.segL = append(u.segL, kit.Segment{Selected: s.on, Hover: p.hoverAt(pr)})
		u.ctls = append(u.ctls, sidCtl{id: s.id, r: pr, act: s.act})
	}
	u.segF = kit.PaintSegments(p.gtx.Ops, p.gtx, r, u.segR, u.segL, u.segF)
	for i, s := range parts {
		pr := u.segR[i]
		w := utf8.RuneCountInString(s.label) * cw
		p.text(pr.Min.X+(pr.Dx()-w)/2, y, w+cw, s.label, u.segF[i])
		if u.hasFocus && u.focusID == s.id {
			kit.FocusRing(p.gtx.Ops, p.gtx, pr, p.gtx.Dp(theme.RadiusButton))
		}
	}
	return r.Max.X + cw/2
}

// iconBtn draws a square icon button at (x, y) with a tooltip (its name
// and the key of cmd, when given) and returns its right edge. on shows a
// toggle that is on.
func (p *sidPainter) iconBtn(id string, x, y int, ic icons.Icon, name string, cmd ide.Command, on bool, act func()) int {
	u := p.u
	h := u.rowH - 2
	w := h + p.gtx.Dp(6)
	r := image.Rect(x, y+1, x+w, y+1+h)
	l := kit.Look{Variant: kit.Ghost, Size: kit.Small, Hover: p.hoverAt(r), Pressed: u.grab == id,
		Focused: u.hasFocus && u.focusID == id}
	if on {
		l.Variant, l.On = kit.Toggle, true
	}
	fg := kit.PaintButton(p.gtx.Ops, p.gtx, r, l)
	s := min(p.gtx.Dp(14), h-2)
	icons.Draw(p.gtx.Ops, ic, image.Rect(r.Min.X+(w-s)/2, r.Min.Y+(h-s)/2, r.Min.X+(w-s)/2+s, r.Min.Y+(h-s)/2+s), fg)
	u.ctls = append(u.ctls, sidCtl{id: id, r: r, act: act})
	p.tip(id, r, name, cmd)
	return r.Max.X + u.cw/2
}

// tip shows the tooltip of the control under the pointer after the delay of
// the shell's buttons.
func (p *sidPainter) tip(id string, r image.Rectangle, name string, cmd ide.Command) {
	u := p.u
	if !p.hoverAt(r) {
		if u.tipID == id {
			u.tipID = ""
		}
		return
	}
	now := p.gtx.Now
	if u.tipID != id {
		u.tipID, u.tipSince = id, now
	}
	if wait := tipDelay - now.Sub(u.tipSince); wait > 0 {
		p.gtx.Execute(op.InvalidateCmd{At: now.Add(wait)})
		return
	}
	keys := ""
	if cmd != "" {
		keys = p.s.shortcut(cmd)
	}
	p.s.tooltip(p.gtx, r, name, keys, true)
}

// card draws the card of a section with its heading at the top of r and
// returns the y of its first row.
func (p *sidPainter) card(r image.Rectangle, title string) int {
	t := tok()
	rad := p.gtx.Dp(theme.RadiusCard - 2)
	kit.FillRRect(p.gtx.Ops, r, rad, t.Border)
	kit.FillRRect(p.gtx.Ops, r.Inset(1), max(rad-1, 0), t.Raised)
	p.text(r.Min.X+p.u.cw, r.Min.Y+p.gtx.Dp(3), r.Dx()-2*p.u.cw, title, t.TextSecondary)
	return r.Min.Y + p.gtx.Dp(3) + p.u.rowH
}

// sidCardPad is the space inside a card under its last row and between
// cards, in dp.
const sidCardPad = 5
