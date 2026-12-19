package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"pagezero/internal/ui/motion"
)

// The one button of the shell. Every toolbar, panel and dialog draws its
// buttons with btn (a button with its own pointer area, hover, press and
// tooltip) or paintBtn (only the drawing, for painters that hit-test their
// rows by hand); package kit paints the box, so the graphics editors share
// the look. A button may have an icon, a label or both; a variant
// (secondary, primary, ghost, toggle), a size (regular, small) and the
// states hover, pressed, focused and disabled. Its tooltip names it and
// shows the key of its command in the active keymap.

// btnSpec describes a button.
type btnSpec struct {
	label   string
	icon    icons.Icon
	iconCol color.NRGBA // the icon's colour; zero: the label's
	variant kit.Variant
	size    kit.Size
	on      bool // a toggle that is on
	off     bool // disabled
	focused bool // has the keyboard: drawn with the focus ring
	mono    bool // the label in the editor's monospaced font (the docks)
	textSp  unit.Sp
	// cmd is the command the button runs: its key shows in the tooltip.
	cmd ide.Command
	// tip is the name the tooltip shows (and a screen reader says); empty:
	// the command's title, else the label. noTip turns the tooltip off.
	tip   string
	noTip bool
	// tipAbove puts the tooltip above the button (a bar at the bottom).
	tipAbove bool
	// left aligns the content to the left instead of centring it.
	left bool
}

// btnState is what a button keeps between frames.
type btnState struct {
	tag     hit
	hover   bool
	pressed bool
	since   time.Time // when the pointer came over it
	// hv and pr fade the fill in and out with the hover and the press.
	hv, pr motion.Value
}

// tipDelay is how long the pointer rests on a button before its tooltip
// shows. Waiting asks for one frame when it ends, not for a frame per
// tick.
var tipDelay = 450 * time.Millisecond

func (b btnSpec) sp() unit.Sp {
	if b.textSp > 0 {
		return b.textSp
	}
	return shellTextSp
}

// btnTextW measures a label in the font of the button.
func (s *state) btnTextW(gtx layout.Context, b btnSpec) int {
	if b.label == "" {
		return 0
	}
	if b.mono {
		return s.monoW(gtx, b.label, b.sp())
	}
	return s.textW(gtx, b.label, b.sp())
}

// btnW is the width of a button that fits its content, in pixels.
func (s *state) btnW(gtx layout.Context, b btnSpec) int {
	pad := kit.PadX(gtx, b.size)
	w := 0
	if b.icon != icons.None {
		w += kit.IconSize(gtx, b.size)
		if b.label == "" {
			// An icon button is square.
			return max(kit.Height(gtx, b.size), w+2*gtx.Dp(4))
		}
		w += gtx.Dp(kit.IconGap)
		pad = pad * 3 / 4
	}
	return w + s.btnTextW(gtx, b) + 2*pad
}

// btnH is the height of a button, in pixels.
func btnH(gtx layout.Context, b btnSpec) int { return kit.Height(gtx, b.size) }

// btnTip is the tooltip of a button: its name and the key of its command.
func (s *state) btnTip(b btnSpec) (name, keys string) {
	name = b.tip
	if name == "" && b.cmd != "" {
		name = s.cmdTitle(b.cmd)
	}
	if name == "" {
		name = b.label
	}
	if b.cmd != "" {
		keys = s.shortcut(b.cmd)
	}
	return name, keys
}

// btnSem is what a screen reader says about a button.
func (s *state) btnSem(b btnSpec) sem {
	name, keys := s.btnTip(b)
	d := sem{role: roleButton, label: name, disabled: b.off, selected: b.on}
	if b.variant == kit.Toggle {
		d.role = roleCheck
	}
	if keys != "" {
		d.desc = keys
	}
	return d
}

// btn draws an interactive button at r (current transform) and reports a
// click. The click acts on the press, as everywhere in the shell.
func (s *state) btn(gtx layout.Context, st *btnState, r image.Rectangle, b btnSpec) bool {
	clicked := s.pressArea(gtx, st, r, b.off, s.btnSem(b))
	if p := s.probe; p != nil && !b.off {
		p.drawn[st] = b.label
		if b.focused {
			p.focused[st] = true
		}
	}
	ht := st.hv.Animate(gtx, st.hover && !b.off)
	pt := st.pr.Animate(gtx, st.pressed && !b.off)
	s.paintBtnT(gtx, r, b, st.hover, st.pressed, true, ht, pt)
	if !b.noTip {
		name, keys := s.btnTip(b)
		s.hoverTip(gtx, st, r, name, keys, b.tipAbove)
	}
	return clicked
}

// pressArea is the pointer area of a control at r: it keeps st's hover and
// press and reports a primary press (never when off). A press asks for a
// frame.
func (s *state) pressArea(gtx layout.Context, st *btnState, r image.Rectangle, off bool, d sem) bool {
	clicked := false
	cur := pointer.CursorPointer
	if off {
		cur = pointer.CursorDefault
	}
	for _, pe := range areaS(gtx, &st.tag, r, pointer.Press|pointer.Release|pointer.Enter|pointer.Leave|pointer.Cancel, cur, d) {
		switch pe.Kind {
		case pointer.Enter:
			if !st.hover {
				st.since = gtx.Now
			}
			st.hover = true
		case pointer.Leave, pointer.Cancel:
			st.hover, st.pressed = false, false
		case pointer.Press:
			if pe.Buttons == pointer.ButtonPrimary && !off {
				st.pressed, clicked = true, true
			}
		case pointer.Release:
			st.pressed = false
		}
	}
	if clicked {
		gtx.Execute(op.InvalidateCmd{})
	}
	return clicked
}

// hoverTip shows the tooltip of a control the pointer rests on: after
// tipDelay, asking for one frame when the wait ends.
func (s *state) hoverTip(gtx layout.Context, st *btnState, r image.Rectangle, name, keys string, above bool) {
	if !st.hover {
		return
	}
	if wait := tipDelay - gtx.Now.Sub(st.since); wait > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
		return
	}
	s.tooltip(gtx, r, name, keys, above)
}

// paintBtn draws a button at r without a pointer area: for painters that
// hit-test their rows themselves and know where the pointer is.
func (s *state) paintBtn(gtx layout.Context, r image.Rectangle, b btnSpec, hover, pressed bool) {
	s.paintBtnT(gtx, r, b, hover, pressed, false, 0, 0)
}

// paintBtnT is paintBtn with the fill eased by ht and pt (how far the
// hover and the press fades are) when eased is set.
func (s *state) paintBtnT(gtx layout.Context, r image.Rectangle, b btnSpec, hover, pressed, eased bool, ht, pt float32) {
	fg := kit.PaintButton(gtx.Ops, gtx, r, kit.Look{
		Variant: b.variant, Size: b.size, On: b.on, Disabled: b.off,
		Hover: hover && !b.off, Pressed: pressed && !b.off, Focused: b.focused,
		Eased: eased, HoverT: ht, PressT: pt,
	})
	ic := kit.IconSize(gtx, b.size)
	tw := s.btnTextW(gtx, b)
	cw := tw
	if b.icon != icons.None {
		cw += ic
		if b.label != "" {
			cw += gtx.Dp(kit.IconGap)
		}
	}
	x := r.Min.X + (r.Dx()-cw)/2
	if b.left {
		x = r.Min.X + kit.PadX(gtx, b.size)*3/4
	}
	if b.icon != icons.None {
		c := fg
		if b.iconCol.A != 0 && !b.off {
			c = b.iconCol
		}
		box := image.Rect(x, r.Min.Y+(r.Dy()-ic)/2, x+ic, r.Min.Y+(r.Dy()-ic)/2+ic)
		icons.Draw(gtx.Ops, b.icon, box, c)
		x += ic + gtx.Dp(kit.IconGap)
	}
	if b.label != "" {
		maxW := r.Max.X - x
		s.drawTextFont(gtx, image.Pt(x, r.Min.Y+s.vcenter(gtx, b.sp(), r.Dy())), b.label, b.sp(), fg, maxW, b.mono)
	}
}

// drawTextFont is drawText in the editor's monospaced font when mono is
// set.
func (s *state) drawTextFont(gtx layout.Context, p image.Point, txt string, size unit.Sp, c color.NRGBA, maxW int, mono bool) int {
	if !mono {
		return s.drawText(gtx, p, txt, size, c, maxW)
	}
	if txt == "" {
		return 0
	}
	if textSpy != nil {
		textSpy(txt)
	}
	lb := material.Label(s.th, size, txt)
	lb.Color, lb.MaxLines, lb.Font = c, 1, view.MonoFont
	g := gtx
	g.Constraints.Min = image.Point{}
	box := image.Pt(maxW, s.lineBox(gtx, size))
	if maxW <= 0 {
		box.X = measureLineFont(gtx, s.th, view.MonoFont, txt, size) + 2
	}
	g.Constraints.Max = box
	defer op.Offset(p).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: box}.Push(gtx.Ops).Pop()
	return lb.Layout(g).Size.X
}

// tooltip draws a tooltip under (or above) the rectangle r of the current
// transform, on top of everything else drawn this frame: a card with the
// name and, dimmer, the keys.
func (s *state) tooltip(gtx layout.Context, r image.Rectangle, name, keys string, above bool) {
	if name == "" {
		return
	}
	if tipSpy != nil {
		tipSpy(name, keys)
	}
	sp := shellTextSp
	pad, gap := gtx.Dp(theme.Space2), gtx.Dp(theme.Space3)
	// A tooltip is at most tipMaxDp wide and inside its area; a longer name
	// wraps at spaces instead of running off the window.
	maxW := gtx.Dp(tipMaxDp)
	if mx := gtx.Constraints.Max.X; mx > 0 {
		maxW = min(maxW, mx-2*gtx.Dp(theme.Space2))
	}
	kw := 0
	if keys != "" {
		kw = gap + s.textW(gtx, keys, sp)
	}
	lines := []string{name}
	if avail := maxW - 2*pad - kw; s.textW(gtx, name, sp) > avail && avail > 0 {
		lines = s.wrapWords(gtx, name, avail)
	}
	tw := 0
	for _, l := range lines {
		tw = max(tw, s.textW(gtx, l, sp))
	}
	lh := s.textH(gtx, sp)
	w := tw + 2*pad
	if keys != "" {
		w += kw
	}
	if maxW > 0 {
		w = min(w, maxW)
	}
	h := lh*len(lines) + gtx.Dp(theme.Space2)
	y := r.Max.Y + gtx.Dp(theme.Space1)
	if above {
		y = r.Min.Y - gtx.Dp(theme.Space1) - h
	}
	box := image.Rect(r.Min.X, y, r.Min.X+w, y+h)
	if mx := gtx.Constraints.Max.X; mx > 0 && box.Max.X > mx {
		// Near the right edge of its area: the tooltip ends there.
		box = box.Sub(image.Pt(min(box.Max.X-mx, box.Min.X), 0))
	}
	m := op.Record(gtx.Ops)
	kit.Card(gtx.Ops, gtx, box)
	ty := box.Min.Y + (h-lh*len(lines))/2
	nw := 0
	for i, l := range lines {
		nw = max(nw, s.drawText(gtx, image.Pt(box.Min.X+pad, ty+i*lh), l, sp, tok().Text, 0))
	}
	if keys != "" {
		s.drawText(gtx, image.Pt(box.Min.X+pad+nw+gap, ty), keys, sp, tok().TextSecondary, 0)
	}
	op.Defer(gtx.Ops, m.Stop())
}

// tipMaxDp is the widest a tooltip gets before its text wraps.
const tipMaxDp unit.Dp = 480

// tipSpy, when set (tests only), sees every tooltip drawn.
var tipSpy func(name, keys string)

// closeBtn draws a close button (a Lucide x on a ghost button that lights
// up under the pointer) at r and reports a click.
func (s *state) closeBtn(gtx layout.Context, st *btnState, r image.Rectangle, tip string) bool {
	return s.btn(gtx, st, r, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: tip})
}

// checkbox draws a check box with its label at p (top left; the row is
// h high) and reports a click. It returns the width it took.
func (s *state) checkbox(gtx layout.Context, st *btnState, p image.Point, h int, label string, checked, disabled bool) (clicked bool, w int) {
	sz := gtx.Dp(kit.CheckSize)
	box := image.Rect(p.X, p.Y+(h-sz)/2, p.X+sz, p.Y+(h-sz)/2+sz)
	w = sz
	if label != "" {
		w += gtx.Dp(theme.Space2) + s.textW(gtx, label, shellTextSp)
	}
	r := image.Rect(p.X, p.Y, p.X+w, p.Y+h)
	cur := pointer.CursorPointer
	if disabled {
		cur = pointer.CursorDefault
	}
	for _, pe := range areaS(gtx, &st.tag, r, pointer.Press|pointer.Release|pointer.Enter|pointer.Leave|pointer.Cancel, cur,
		sem{role: roleCheck, label: label, selected: checked, disabled: disabled}) {
		switch pe.Kind {
		case pointer.Enter:
			st.hover = true
		case pointer.Leave, pointer.Cancel:
			st.hover = false
		case pointer.Press:
			if pe.Buttons == pointer.ButtonPrimary && !disabled {
				clicked = true
			}
		}
	}
	kit.PaintCheck(gtx.Ops, gtx, box, kit.CheckLook{Checked: checked, Disabled: disabled, Hover: st.hover})
	if label != "" {
		c := tok().Text
		if disabled {
			c = tok().TextDisabled
		}
		s.drawText(gtx, image.Pt(box.Max.X+gtx.Dp(theme.Space2), p.Y+s.vcenter(gtx, shellTextSp, h)), label, shellTextSp, c, 0)
	}
	if clicked {
		gtx.Execute(op.InvalidateCmd{})
	}
	return clicked, w
}

// segState is what a segmented control keeps between frames.
type segState struct {
	parts []btnState
}

// segmented draws a segmented control (one choice of a few) at r with
// equal parts and returns the part clicked, or -1.
func (s *state) segmented(gtx layout.Context, st *segState, r image.Rectangle, labels []string, sel int) int {
	for len(st.parts) < len(labels) {
		st.parts = append(st.parts, btnState{})
	}
	n := len(labels)
	if n == 0 {
		return -1
	}
	parts := make([]image.Rectangle, n)
	looks := make([]kit.Segment, n)
	clicked := -1
	for i := range labels {
		p := image.Rect(r.Min.X+r.Dx()*i/n, r.Min.Y, r.Min.X+r.Dx()*(i+1)/n, r.Max.Y)
		parts[i] = p
		ps := &st.parts[i]
		for _, pe := range areaS(gtx, &ps.tag, p, pointer.Press|pointer.Enter|pointer.Leave|pointer.Cancel, pointer.CursorPointer,
			sem{role: roleButton, label: labels[i], selected: i == sel}) {
			switch pe.Kind {
			case pointer.Enter:
				ps.hover = true
			case pointer.Leave, pointer.Cancel:
				ps.hover = false
			case pointer.Press:
				if pe.Buttons == pointer.ButtonPrimary {
					clicked = i
				}
			}
		}
		looks[i] = kit.Segment{Selected: i == sel, Hover: ps.hover, Eased: true, HoverT: ps.hv.Animate(gtx, ps.hover)}
	}
	fgs := kit.PaintSegments(gtx.Ops, gtx, r, parts, looks, nil)
	for i, l := range labels {
		p := parts[i]
		tw := s.textW(gtx, l, shellTextSp)
		s.drawText(gtx, image.Pt(p.Min.X+(p.Dx()-tw)/2, p.Min.Y+s.vcenter(gtx, shellTextSp, p.Dy())), l, shellTextSp, fgs[i], p.Dx())
	}
	if clicked >= 0 {
		gtx.Execute(op.InvalidateCmd{})
	}
	return clicked
}

// closeMark draws the close button of a header that hit-tests its parts by
// hand: a Lucide x centred in r, on a ghost button that lights up when
// hover is set.
func (s *state) closeMark(gtx layout.Context, r image.Rectangle, hover bool) {
	side := min(r.Dx(), r.Dy(), gtx.Dp(22))
	box := image.Rect(r.Min.X+(r.Dx()-side)/2, r.Min.Y+(r.Dy()-side)/2, r.Min.X+(r.Dx()-side)/2+side, r.Min.Y+(r.Dy()-side)/2+side)
	s.paintBtn(gtx, box, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small}, hover, false)
}

// btnFor returns the button state kept for a pointer tag, for windows that
// keep their buttons' tags as hits. The tags are fields that live as long
// as their window, so the map stays small; it is dropped when it is not.
func (s *state) btnFor(h *hit) *btnState {
	if s.btnByHit == nil || len(s.btnByHit) > 512 {
		s.btnByHit = map[*hit]*btnState{}
	}
	st := s.btnByHit[h]
	if st == nil {
		st = new(btnState)
		s.btnByHit[h] = st
	}
	return st
}

// dialogBtn draws a regular button of a dialog or window (def: the primary
// one) and runs act on a click.
func (s *state) dialogBtn(gtx layout.Context, h *hit, r image.Rectangle, label string, sp unit.Sp, def bool, act func()) {
	b := btnSpec{label: label, textSp: sp, noTip: true}
	if def {
		b.variant = kit.Primary
	}
	if s.btn(gtx, s.btnFor(h), r, b) {
		act()
	}
}

// ringBtn draws a button that is a stop of the dialog's focus ring: it shows
// the ring when it has the keyboard, and Enter or Space press it. It
// reports a press.
func (s *state) ringBtn(gtx layout.Context, ring *dlgRing, h *hit, r image.Rectangle, b btnSpec) bool {
	pressed := false
	if !b.off {
		b.focused, pressed = ring.button(gtx)
	}
	if pressed && s.probeFire(h) {
		pressed = false
	}
	return s.btn(gtx, s.btnFor(h), r, b) || pressed
}

// ringDialogBtn is dialogBtn as a stop of the focus ring.
func (s *state) ringDialogBtn(gtx layout.Context, ring *dlgRing, h *hit, r image.Rectangle, label string, sp unit.Sp, def bool, act func()) {
	s.ringDialogBtnOff(gtx, ring, h, r, label, sp, def, false, act)
}

// ringDialogBtnOff is ringDialogBtn that can be disabled: a disabled button
// is drawn dimmed, is not a stop of the ring and does nothing.
func (s *state) ringDialogBtnOff(gtx layout.Context, ring *dlgRing, h *hit, r image.Rectangle, label string, sp unit.Sp, def, off bool, act func()) {
	b := btnSpec{label: label, textSp: sp, noTip: true, off: off}
	if def {
		b.variant = kit.Primary
	}
	if s.ringBtn(gtx, ring, h, r, b) {
		act()
	}
}

// btnProbe is what a test sees of the buttons: the ones drawn (by their
// state, with the label), the ones that had the keyboard ring and the keys
// that pressed one. While a probe is set, a key press is only counted: the
// button's action does not run.
type btnProbe struct {
	drawn   map[*btnState]string
	focused map[*btnState]bool
	fired   map[*btnState]int
}

func newBtnProbe() *btnProbe {
	return &btnProbe{drawn: map[*btnState]string{}, focused: map[*btnState]bool{}, fired: map[*btnState]int{}}
}

// probeFire counts a keyboard press of the button h and reports whether a
// probe took it (the action must not run).
func (s *state) probeFire(h *hit) bool {
	if s.probe == nil {
		return false
	}
	s.probe.fired[s.btnFor(h)]++
	return true
}

// probeFocus tells the probe that the button h has the keyboard.
func (s *state) probeFocus(h *hit) {
	if s.probe != nil {
		s.probe.focused[s.btnFor(h)] = true
	}
}
