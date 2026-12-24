package gfxed

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"pagezero/internal/ui/motion"
)

// The chrome of the editors: the bar of controls on top, the palette of
// tools at the left of the canvas, the panel of properties at the right and
// the animation bar of the sprites. Controls are data (ctl) collected into
// slices the editor keeps from frame to frame, their actions are plain
// functions with an argument, and the numbers they show come from tables, so
// laying the chrome out allocates nothing per frame. The hover fades in and
// out (package motion, off with Reduce motion) and asks for frames only
// while it runs; a tooltip asks for one frame when its wait ends.

// ctlKind is the kind of a control.
type ctlKind uint8

const (
	cIcon     ctlKind = iota // a square icon button; a toggle when tog
	cButton                  // a button with a label and an optional icon
	cSeg                     // one part of a segmented control: parts in a row with the same seg share a frame
	cStep                    // a stepper: minus, the value, plus (act gets -1 or +1)
	cText                    // a label
	cSwatch                  // a C64 colour swatch
	cSlot                    // a colour slot: its swatch, its name and its colour
	cGap                     // the end of a group
	cBreak                   // the end of a line
	cMapStop                 // the map of a tile/map project as a stop of the ring
	cMuxList                 // the placement list of the multiplexer panel as a stop
	cMuxGraph                // the raster graph of the multiplexer panel as a stop
)

// actFn is the action of a control; arg is the control's arg (a stepper
// passes -1 or +1 instead).
type actFn func(e *Editor, arg int)

// noNum is a ctl.num that shows no number.
const noNum = -1 << 30

// ctl is one control of the chrome.
type ctl struct {
	id   string
	kind ctlKind
	icon icons.Icon
	// fill draws the icon's shape filled (the filled rectangle and ellipse
	// tools).
	fill  bool
	label string
	// num (and num2 after a slash) follow the label; hex shows num as $XX.
	num, num2 int
	hex       bool
	// of is the word between num and num2 ("1 of 4"); sepRaw is the text
	// between them as it is (", "); both empty: a slash. tail is text after
	// the numbers ("0, 4 in all").
	of, sepRaw, tail string
	glue             bool // tail follows with no space ("17x")
	// tip is the name the tooltip shows; empty: the label. keyN and keyM
	// are the key of the action, shown next to the name.
	tip  string
	keyN key.Name
	keyM key.Modifiers
	on   bool
	tog  bool // a toggle: drawn on or off
	off  bool // disabled
	// w is a fixed width in dp; 0 fits the content.
	w      int
	colour int
	seg    int
	// idDec and idInc are the minus and plus of a stepper.
	idDec, idInc string
	act          actFn
	arg          int
	right        actFn // the secondary button (a swatch: the paper)
	ring         int   // a swatch: 2 rings the paper of a bitmap
	// grp is the group of the keyboard ring the control was drawn in (see
	// ring.go); set when the control joins the ring.
	grp int
	// join: a gap that does not end the group of the ring (softGap), or a
	// stepper that stays in the group of its neighbours instead of being a
	// group of its own. In such a group Up and Down move between the
	// controls, and Left and Right change the value of a stepper.
	join bool
}

// ctlNums are the texts of the numbers the chrome shows, made once.
var ctlNums = func() (out [1024]string) {
	for i := range out {
		out[i] = itoa(i)
	}
	return out
}()

// ctlHex are the texts $00 to $FF.
var ctlHex = func() (out [256]string) {
	for i := range out {
		out[i] = hex2(i)
	}
	return out
}()

// numText is the text of a number, from the table when it is in it.
func numText(n int) string {
	if n >= 0 && n < len(ctlNums) {
		return ctlNums[n]
	}
	return itoa(n)
}

// tipDelay is how long the pointer rests on a control before its tooltip
// shows.
const tipDelay = 450 * time.Millisecond

// twKey is a measured text.
type twKey struct {
	s    string
	size float32
}

// textW is the width of a single line of text in pixels, measured once per
// text and size.
func (e *Editor) textW(gtx layout.Context, th *material.Theme, s string, size float32) int {
	if s == "" {
		return 0
	}
	if e.tw == nil || e.twMetric != gtx.Metric || e.twTheme != th || len(e.tw) > 1024 {
		e.tw = map[twKey]int{}
		e.twMetric, e.twTheme = gtx.Metric, th
	}
	k := twKey{s, size}
	if w, ok := e.tw[k]; ok {
		return w
	}
	m := op.Record(gtx.Ops)
	l := material.Label(th, unit.Sp(size), s)
	l.MaxLines = 1
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<16)}
	d := l.Layout(g)
	m.Stop()
	e.tw[k] = d.Size.X
	return d.Size.X
}

// ctlSp is the text size of the chrome.
const ctlSp = 12

// ctlH is the height of a control in pixels.
func ctlH(gtx layout.Context) int { return gtx.Dp(26) }

// labelW is the width of a control's label with its numbers.
func (e *Editor) labelW(gtx layout.Context, th *material.Theme, c *ctl) int {
	w := e.textW(gtx, th, c.label, ctlSp)
	sp := e.textW(gtx, th, " ", ctlSp)
	if c.num != noNum {
		if c.label != "" {
			w += sp
		}
		if c.hex {
			w += e.textW(gtx, th, ctlHex[c.num&255], ctlSp)
		} else {
			w += e.textW(gtx, th, numText(c.num), ctlSp)
		}
		if c.num2 != noNum {
			w += e.textW(gtx, th, c.sep(), ctlSp) + e.textW(gtx, th, numText(c.num2), ctlSp)
		}
		if c.tail != "" {
			w += c.tailGap(sp) + e.textW(gtx, th, c.tail, ctlSp)
		}
	}
	return w
}

// tailGap is the space before the tail.
func (c *ctl) tailGap(sp int) int {
	if c.glue {
		return 0
	}
	return sp
}

// sep is what stands between num and num2.
func (c *ctl) sep() string {
	if c.sepRaw != "" {
		return c.sepRaw
	}
	if c.of != "" {
		return " " + c.of + " "
	}
	return "/"
}

// drawLabel draws a control's label with its numbers from x, vertically
// centred in the rows y to y+h, clipped at maxX.
func (e *Editor) drawLabel(gtx layout.Context, th *material.Theme, c *ctl, x, y, h, maxX int, col color.NRGBA) {
	ty := y + (h-gtx.Sp(14))/2
	if c.label != "" {
		text(gtx, th, c.label, image.Pt(x, ty), col, ctlSp)
		x += e.textW(gtx, th, c.label, ctlSp) + e.textW(gtx, th, " ", ctlSp)
	}
	if c.num == noNum || x >= maxX {
		return
	}
	s := numText(c.num)
	if c.hex {
		s = ctlHex[c.num&255]
	}
	text(gtx, th, s, image.Pt(x, ty), col, ctlSp)
	if c.num2 != noNum {
		x += e.textW(gtx, th, s, ctlSp)
		text(gtx, th, c.sep(), image.Pt(x, ty), col, ctlSp)
		x += e.textW(gtx, th, c.sep(), ctlSp)
		s = numText(c.num2)
		text(gtx, th, s, image.Pt(x, ty), col, ctlSp)
	}
	if c.tail != "" {
		x += e.textW(gtx, th, s, ctlSp) + c.tailGap(e.textW(gtx, th, " ", ctlSp))
		text(gtx, th, c.tail, image.Pt(x, ty), col, ctlSp)
	}
}

// ctlW is the width of a control in pixels.
func (e *Editor) ctlW(gtx layout.Context, th *material.Theme, c *ctl) int {
	if c.w > 0 {
		return gtx.Dp(unit.Dp(c.w))
	}
	h := ctlH(gtx)
	pad := gtx.Dp(8)
	switch c.kind {
	case cIcon:
		return h
	case cSwatch:
		return gtx.Dp(20)
	case cGap, cBreak:
		return 0
	case cText:
		return e.labelW(gtx, th, c) + gtx.Dp(2)
	case cStep:
		return 2*gtx.Dp(22) + max(e.labelW(gtx, th, c)+2*pad, gtx.Dp(34))
	case cSlot:
		return gtx.Dp(18) + gtx.Dp(6) + e.labelW(gtx, th, c) + 2*pad
	}
	w := e.labelW(gtx, th, c) + 2*pad
	if c.icon != icons.None {
		w += gtx.Dp(14)
		if c.label != "" || c.num != noNum {
			w += gtx.Dp(5)
		}
	}
	return w
}

// hovered reports and keeps whether the pointer is over the control with the
// id, from the events of its area. It starts and ends the tooltip's wait.
func (e *Editor) hovered(gtx layout.Context, id string, evs []pointer.Event) bool {
	if e.btnHover == nil {
		e.btnHover = map[string]bool{}
	}
	for _, ev := range evs {
		switch ev.Kind {
		case pointer.Enter, pointer.Move:
			if !e.btnHover[id] {
				e.btnHover[id] = true
				e.tipID, e.tipSince = id, gtx.Now
			}
		case pointer.Leave, pointer.Cancel:
			delete(e.btnHover, id)
			if e.tipID == id {
				e.tipID = ""
			}
		case pointer.Press:
			// A click hides the tooltip until the pointer comes back.
			if e.tipID == id {
				e.tipID = ""
			}
		}
	}
	return e.btnHover[id]
}

// fade is how far (0 to 1) the hover of the control with the id has faded in.
// A control that was never hovered has no state and costs a map lookup.
func (e *Editor) fade(gtx layout.Context, id string, hover bool) float32 {
	v := e.hoverV[id]
	if v == nil {
		if !hover {
			return 0
		}
		if e.hoverV == nil {
			e.hoverV = map[string]*motion.Value{}
		}
		v = new(motion.Value)
		e.hoverV[id] = v
	}
	return v.Animate(gtx, hover)
}

// press runs a control's action for the presses among the events.
func (e *Editor) press(gtx layout.Context, c *ctl, evs []pointer.Event, arg int) {
	for _, ev := range evs {
		if ev.Kind != pointer.Press || c.off {
			continue
		}
		switch {
		case ev.Buttons.Contain(pointer.ButtonSecondary) && c.right != nil:
			c.right(e, c.arg)
		case ev.Buttons.Contain(pointer.ButtonPrimary) && c.act != nil:
			c.act(e, arg)
		default:
			continue
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// hitArea registers the pointer area of a control at r and returns its events
// and whether the pointer is over it. It records where the control is.
func (e *Editor) hitArea(gtx layout.Context, id string, r image.Rectangle, d semInfo) ([]pointer.Event, bool) {
	// Only the part inside its panel can be reached.
	r = r.Intersect(e.visR)
	if r.Empty() {
		return nil, false
	}
	if e.rects == nil {
		e.rects = map[string]image.Rectangle{}
	}
	e.rects[id] = r
	st := op.Offset(r.Min).Push(gtx.Ops)
	e.sem = d
	evs := e.area(gtx, id, r.Size(), false)
	st.Pop()
	return evs, e.hovered(gtx, id, evs)
}

// tipFor remembers the tooltip of the control under the pointer, drawn at the
// end of the chrome.
func (e *Editor) tipFor(id string, r image.Rectangle, c *ctl) {
	if e.tipID != id {
		return
	}
	e.tipCtl = *c
	e.tipR = r
	e.tipSet = true
	e.tipSide = e.sideNow
}

// drawCtl draws one control at r and handles its input.
func (e *Editor) drawCtl(gtx layout.Context, th *material.Theme, r image.Rectangle, c *ctl) {
	switch c.kind {
	case cGap, cBreak:
		return
	case cText:
		e.drawLabel(gtx, th, c, r.Min.X, r.Min.Y, r.Dy(), r.Max.X, colDim())
		return
	case cStep:
		e.drawStep(gtx, th, r, c)
		if !c.off {
			e.ringAdd(gtx, r, c, max(gtx.Dp(theme.FocusRing), 1))
		}
		return
	}
	evs, hover := e.hitArea(gtx, c.id, r, e.ctlSem(c))
	e.press(gtx, c, evs, c.arg)
	if !c.off && c.kind != cText {
		e.ringAdd(gtx, r, c, max(gtx.Dp(2), 1))
	}
	ht := e.fade(gtx, c.id, hover && !c.off)
	switch c.kind {
	case cSwatch:
		e.drawSwatch(gtx, r, c, ht)
		e.tipFor(c.id, r, c)
		return
	case cSlot:
		e.drawSlot(gtx, th, r, c, ht)
		e.tipFor(c.id, r, c)
		return
	}
	l := kit.Look{Variant: kit.Secondary, Size: kit.Small, Hover: hover, Disabled: c.off, Eased: true, HoverT: ht}
	switch {
	case c.tog:
		l.Variant, l.On = kit.Toggle, c.on
	case c.kind == cIcon:
		l.Variant = kit.Ghost
	}
	fg := kit.PaintButton(gtx.Ops, gtx, r, l)
	if c.kind == cIcon {
		e.drawIcon(gtx, c, r, fg)
		e.tipFor(c.id, r, c)
		return
	}
	// The content is centred: a button squeezed by flow has less padding.
	x := r.Min.X + max((r.Dx()-(e.ctlW(gtx, th, c)-2*gtx.Dp(8)))/2, gtx.Dp(4))
	if c.icon != icons.None {
		ic := gtx.Dp(14)
		e.drawIcon(gtx, c, image.Rect(x, r.Min.Y+(r.Dy()-ic)/2, x+ic, r.Min.Y+(r.Dy()-ic)/2+ic), fg)
		x += ic + gtx.Dp(5)
	}
	e.drawLabel(gtx, th, c, x, r.Min.Y, r.Dy(), r.Max.X, fg)
	if c.tip != "" {
		e.tipFor(c.id, r, c)
	}
}

// drawIcon draws the icon of a control centred in r.
func (e *Editor) drawIcon(gtx layout.Context, c *ctl, r image.Rectangle, col color.NRGBA) {
	s := min(gtx.Dp(16), r.Dx(), r.Dy())
	box := image.Rect(r.Min.X+(r.Dx()-s)/2, r.Min.Y+(r.Dy()-s)/2, r.Min.X+(r.Dx()-s)/2+s, r.Min.Y+(r.Dy()-s)/2+s)
	if c.fill {
		// The shape of a filled tool: the icon's area filled, then its
		// outline.
		in := box.Inset(max(s*3/24, 1))
		if c.icon == icons.Circle {
			kit.FillRRect(gtx.Ops, in, in.Dx()/2, col)
		} else {
			kit.FillRRect(gtx.Ops, in, max(s*2/24, 1), col)
		}
	}
	icons.Draw(gtx.Ops, c.icon, box, col)
}

// drawSwatch draws a C64 colour swatch: the colour itself (it never follows
// the theme), a ring for the colour of the selected slot and a thin one for
// the paper of a bitmap.
func (e *Editor) drawSwatch(gtx layout.Context, r image.Rectangle, c *ctl, ht float32) {
	t := theme.Active()
	rad := gtx.Dp(3)
	kit.FillRRect(gtx.Ops, r, rad, t.Border)
	kit.FillRRect(gtx.Ops, r.Inset(1), max(rad-1, 0), e.rgb(c.colour))
	switch {
	case c.on:
		kit.Ring(gtx.Ops, r.Inset(-1), rad+1, float32(max(gtx.Dp(2), 2)), t.Focus)
		kit.Ring(gtx.Ops, r.Inset(2), max(rad-2, 0), 1, kit.OnFill(e.rgb(c.colour)))
	case c.ring == 2:
		kit.Ring(gtx.Ops, r.Inset(2), max(rad-2, 0), 1, kit.OnFill(e.rgb(c.colour)))
	case ht > 0:
		kit.Ring(gtx.Ops, r, rad, 1, kit.Lerp(color.NRGBA{}, t.TextSecondary, ht))
	}
}

// drawSlot draws a colour slot: a swatch of its colour, its name and, under
// it, the colour's name and number. The selected slot is filled with the
// selection colour.
func (e *Editor) drawSlot(gtx layout.Context, th *material.Theme, r image.Rectangle, c *ctl, ht float32) {
	t := theme.Active()
	rad := gtx.Dp(theme.RadiusButton - 2)
	switch {
	case c.on:
		kit.FillRRect(gtx.Ops, r, rad, t.Border)
		kit.FillRRect(gtx.Ops, r.Inset(1), max(rad-1, 0), t.Selection)
		kit.FillRRect(gtx.Ops, image.Rect(r.Min.X, r.Min.Y+gtx.Dp(4), r.Min.X+gtx.Dp(3), r.Max.Y-gtx.Dp(4)), 1, t.Accent)
	case ht > 0:
		kit.FillRRect(gtx.Ops, r, rad, kit.Lerp(color.NRGBA{}, t.Hover, ht))
	}
	s := gtx.Dp(18)
	sw := image.Rect(r.Min.X+gtx.Dp(8), r.Min.Y+(r.Dy()-s)/2, r.Min.X+gtx.Dp(8)+s, r.Min.Y+(r.Dy()-s)/2+s)
	kit.FillRRect(gtx.Ops, sw, gtx.Dp(3), t.Border)
	kit.FillRRect(gtx.Ops, sw.Inset(1), gtx.Dp(2), e.rgb(c.colour))
	x := sw.Max.X + gtx.Dp(8)
	if r.Dy() >= gtx.Dp(30) {
		// Two lines: the slot, then its colour.
		text(gtx, th, c.label, image.Pt(x, r.Min.Y+gtx.Dp(2)), colText(), ctlSp)
		y2 := r.Min.Y + r.Dy()/2
		text(gtx, th, ctlNums[c.colour&15], image.Pt(x, y2), colDim(), 11)
		text(gtx, th, colourName(e.tr, c.colour), image.Pt(x+e.textW(gtx, th, "00", 11)+gtx.Dp(4), y2), colDim(), 11)
		return
	}
	e.drawLabel(gtx, th, &ctl{label: c.label, num: noNum}, x, r.Min.Y, r.Dy(), r.Max.X, colText())
}

// drawStep draws a stepper: a minus button, the value and a plus button in
// one frame. The wheel over the value steps it too.
func (e *Editor) drawStep(gtx layout.Context, th *material.Theme, r image.Rectangle, c *ctl) {
	bw := gtx.Dp(22)
	dec := image.Rect(r.Min.X, r.Min.Y, r.Min.X+bw, r.Max.Y)
	inc := image.Rect(r.Max.X-bw, r.Min.Y, r.Max.X, r.Max.Y)
	mid := image.Rect(dec.Max.X, r.Min.Y, inc.Min.X, r.Max.Y)
	t := theme.Active()
	rad := gtx.Dp(theme.RadiusButton - 2)
	kit.FillRRect(gtx.Ops, r, rad, t.Border)
	kit.FillRRect(gtx.Ops, r.Inset(1), max(rad-1, 0), t.Base)
	for i, p := range [2]image.Rectangle{dec, inc} {
		id, ic, d := c.idDec, icons.Minus, -1
		if i == 1 {
			id, ic, d = c.idInc, icons.Plus, 1
		}
		sd := semInfo{role: semantic.Button, label: e.tr.T("gfx_a11y_step_dec"), disabled: c.off}
		if i == 1 {
			sd.label = e.tr.T("gfx_a11y_step_inc")
		}
		sd.desc = c.label
		evs, hover := e.hitArea(gtx, id, p, sd)
		e.press(gtx, c, evs, d)
		fg := kit.PaintButton(gtx.Ops, gtx, p.Inset(1), kit.Look{Variant: kit.Ghost, Size: kit.Small, Hover: hover, Disabled: c.off,
			Eased: true, HoverT: e.fade(gtx, id, hover && !c.off)})
		e.drawIcon(gtx, &ctl{icon: ic}, p, fg)
		if !c.off {
			// The tooltip tells which keys step it (a grouped stepper takes
			// Left and Right only, so that Up and Down move on).
			tc := *c
			tc.id, tc.kind, tc.keyN = id, cButton, ""
			tc.tip = e.tr.T("gfx_step_tip")
			if c.join {
				tc.tip = e.tr.T("gfx_step_tip_group")
			}
			if c.tip != "" {
				tc.tip = c.tip + ": " + tc.tip
			}
			e.tipFor(id, p, &tc)
		}
	}
	// The value: the wheel steps it.
	if !mid.Overlaps(e.visR) {
		return
	}
	if e.rects == nil {
		e.rects = map[string]image.Rectangle{}
	}
	e.rects[c.id] = mid
	st := op.Offset(mid.Min).Push(gtx.Ops)
	e.sem = semInfo{role: semantic.Button, label: c.label, desc: numText(c.num), disabled: c.off}
	if c.label == "" {
		e.sem.label = e.tr.T("gfx_a11y_value")
	}
	evs := e.area(gtx, c.id, mid.Size(), true)
	st.Pop()
	for _, ev := range evs {
		if ev.Kind == pointer.Scroll && c.act != nil && !c.off {
			switch {
			case ev.Scroll.Y < 0:
				c.act(e, 1)
			case ev.Scroll.Y > 0:
				c.act(e, -1)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	fill(gtx, image.Rect(dec.Max.X, r.Min.Y+1, dec.Max.X+1, r.Max.Y-1), t.Border)
	fill(gtx, image.Rect(inc.Min.X-1, r.Min.Y+1, inc.Min.X, r.Max.Y-1), t.Border)
	lw := e.labelW(gtx, th, c)
	e.drawLabel(gtx, th, c, mid.Min.X+(mid.Dx()-lw)/2, r.Min.Y, r.Dy(), mid.Max.X, colText())
}

// segRun is the end of the segmented control that starts at cs[i].
func segRun(cs []ctl, i int) int {
	j := i
	for j < len(cs) && cs[j].kind == cSeg && cs[j].seg == cs[i].seg {
		j++
	}
	return j
}

// drawSegs draws the segmented control of cs[i:j] at r with the parts' widths
// in ws[i:j].
func (e *Editor) drawSegs(gtx layout.Context, th *material.Theme, r image.Rectangle, cs []ctl, ws []int, i, j int) {
	e.segParts, e.segLooks, e.segFg = e.segParts[:0], e.segLooks[:0], e.segFg[:0]
	x := r.Min.X
	for k := i; k < j; k++ {
		p := image.Rect(x, r.Min.Y, x+ws[k], r.Max.Y)
		x = p.Max.X
		evs, hover := e.hitArea(gtx, cs[k].id, p, e.ctlSem(&cs[k]))
		e.press(gtx, &cs[k], evs, cs[k].arg)
		e.segParts = append(e.segParts, p)
		e.segLooks = append(e.segLooks, kit.Segment{Selected: cs[k].on, Hover: hover, Disabled: cs[k].off,
			Eased: true, HoverT: e.fade(gtx, cs[k].id, hover && !cs[k].off)})
	}
	e.segFg = kit.PaintSegments(gtx.Ops, gtx, r, e.segParts, e.segLooks, e.segFg)
	for k := i; k < j; k++ {
		p := e.segParts[k-i]
		c := &cs[k]
		if !c.off {
			e.ringAdd(gtx, p, c, max(gtx.Dp(2), 1))
		}
		cw := e.labelW(gtx, th, c)
		if c.icon != icons.None {
			ic := gtx.Dp(14)
			if c.label == "" {
				e.drawIcon(gtx, c, p, e.segFg[k-i])
			} else {
				x := p.Min.X + (p.Dx()-cw-ic-gtx.Dp(5))/2
				e.drawIcon(gtx, c, image.Rect(x, p.Min.Y, x+ic, p.Max.Y), e.segFg[k-i])
				e.drawLabel(gtx, th, c, x+ic+gtx.Dp(5), p.Min.Y, p.Dy(), p.Max.X, e.segFg[k-i])
			}
		} else {
			e.drawLabel(gtx, th, c, p.Min.X+(p.Dx()-cw)/2, p.Min.Y, p.Dy(), p.Max.X, e.segFg[k-i])
		}
		e.tipFor(c.id, p, c)
	}
}

// flow lays controls out from left to right in r, a line of height h at a
// time; a group (the controls up to a cGap) that does not fit on the line
// starts the next one. It returns the bottom of the last line.
func (e *Editor) flow(gtx layout.Context, th *material.Theme, r image.Rectangle, h int, cs []ctl) int {
	return e.flowAt(gtx, th, r, h, cs, true)
}

// flowH is the height flow would take in the width w.
func (e *Editor) flowH(gtx layout.Context, th *material.Theme, w, h int, cs []ctl) int {
	return e.flowAt(gtx, th, image.Rect(0, 0, w, 1<<20), h, cs, false)
}

func (e *Editor) flowAt(gtx layout.Context, th *material.Theme, r image.Rectangle, h int, cs []ctl, draw bool) int {
	gap := gtx.Dp(4)
	ggap := gtx.Dp(12)
	e.ws = e.ws[:0]
	for i := range cs {
		e.ws = append(e.ws, e.ctlW(gtx, th, &cs[i]))
	}
	x, y := r.Min.X, r.Min.Y
	for i := 0; i < len(cs); {
		if cs[i].kind == cBreak {
			x, y = r.Min.X, y+h+gap
			i++
			continue
		}
		if cs[i].kind == cGap {
			if x > r.Min.X {
				x += ggap - gap
			}
			if draw && !cs[i].join {
				e.grp++ // a gap ends a group of the keyboard ring
			}
			i++
			continue
		}
		// The group's width decides the line.
		gw := 0
		for k := i; k < len(cs) && cs[k].kind != cGap && cs[k].kind != cBreak; k++ {
			gw += e.ws[k] + gap
		}
		if x > r.Min.X && x+gw-gap > r.Max.X {
			x, y = r.Min.X, y+h+gap
		}
		if gw-gap > r.Dx() && r.Dx() > 0 {
			// Wider than a whole line: the labelled buttons give up half
			// of their padding before they wrap one by one.
			for k := i; k < len(cs) && cs[k].kind != cGap && cs[k].kind != cBreak; k++ {
				if c := &cs[k]; c.kind == cButton && c.w == 0 && (c.label != "" || c.num != noNum) {
					e.ws[k] -= gtx.Dp(8)
				}
			}
		}
		if cs[i].kind == cSeg {
			j := segRun(cs, i)
			w := 0
			for k := i; k < j; k++ {
				w += e.ws[k]
			}
			if w > r.Dx() && r.Dx() > 0 {
				// Wider than the space: the parts shrink alike.
				for k := i; k < j; k++ {
					e.ws[k] = e.ws[k] * r.Dx() / w
				}
				w = 0
				for k := i; k < j; k++ {
					w += e.ws[k]
				}
			}
			if x > r.Min.X && x+w > r.Max.X {
				x, y = r.Min.X, y+h+gap
			}
			if draw {
				e.drawSegs(gtx, th, image.Rect(x, y, x+w, y+h), cs, e.ws, i, j)
			}
			x += w + gap
			i = j
			continue
		}
		w := e.ws[i]
		if cs[i].kind == cText && cs[i].num == noNum && r.Dx() > 0 && x+w > r.Max.X {
			// A text wider than the space wraps at its spaces instead of
			// running out of the panel.
			if x > r.Min.X {
				x, y = r.Min.X, y+h+gap
			}
			lines := e.wrapLabel(gtx, th, cs[i].label, r.Dx())
			// the lines of a wrapped text sit one text line apart, not one
			// control height
			lh := min(h, gtx.Sp(14)+gtx.Dp(3))
			for k, ln := range lines {
				lw := e.textW(gtx, th, ln, ctlSp) + gtx.Dp(2)
				if draw {
					e.drawLabel(gtx, th, &ctl{kind: cText, label: ln, num: noNum, num2: noNum}, r.Min.X, y, lh, r.Max.X, colDim())
				}
				if k < len(lines)-1 {
					y += lh
				} else {
					x = r.Min.X + lw
				}
			}
			x += gap
			i++
			continue
		}
		if x > r.Min.X && x+w > r.Max.X {
			x, y = r.Min.X, y+h+gap
		}
		if draw {
			e.drawCtl(gtx, th, image.Rect(x, y, min(x+w, max(r.Max.X, x+gtx.Dp(20))), y+h), &cs[i])
		}
		x += w + gap
		i++
	}
	return y + h
}

// toolGrid lays icon controls out in a grid of cols columns from the top
// left of r; a cGap ends the row and draws a divider. It returns the bottom.
func (e *Editor) toolGrid(gtx layout.Context, th *material.Theme, r image.Rectangle, cols int, cs []ctl) int {
	return e.gridAt(gtx, th, r, cols, cs, true)
}

// gridAt is toolGrid; it draws nothing unless draw is set.
func (e *Editor) gridAt(gtx layout.Context, th *material.Theme, r image.Rectangle, cols int, cs []ctl, draw bool) int {
	s := gtx.Dp(30)
	gap := gtx.Dp(2)
	x, y, col := r.Min.X, r.Min.Y, 0
	for i := range cs {
		if cs[i].kind == cGap {
			if draw {
				e.grp++
			}
			if col > 0 {
				y += s + gap
			}
			col = 0
			y += gtx.Dp(4)
			if draw {
				fill(gtx, image.Rect(r.Min.X+gtx.Dp(4), y, r.Max.X-gtx.Dp(4), y+1), theme.Active().Border)
			}
			y += gtx.Dp(5)
			continue
		}
		if cs[i].kind == cText {
			// A heading of a section of the palette.
			if draw {
				text(gtx, th, cs[i].label, image.Pt(r.Min.X+gtx.Dp(2), y), colDim(), 10)
			}
			y += gtx.Dp(14)
			col = 0
			continue
		}
		cell := image.Rect(x+col*(s+gap), y, x+col*(s+gap)+s, y+s)
		if draw {
			e.drawCtl(gtx, th, cell, &cs[i])
		}
		col++
		if col == cols {
			col = 0
			y += s + gap
		}
	}
	if col > 0 {
		y += s + gap
	}
	return y
}

// heading draws the heading of a section of the properties panel at y and
// returns the y under it.
func (e *Editor) heading(gtx layout.Context, th *material.Theme, x, y, w int, s string) int {
	text(gtx, th, s, image.Pt(x, y), colText(), 12)
	y += gtx.Dp(18)
	return y
}

// drawTip draws the tooltip of the control the pointer rests on, over
// everything else; while it waits it asks for one frame when the wait ends.
func (e *Editor) drawTip(gtx layout.Context, th *material.Theme, size image.Point) {
	if !e.tipSet || e.tipID == "" {
		return
	}
	if wait := tipDelay - gtx.Now.Sub(e.tipSince); wait > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
		return
	}
	c := &e.tipCtl
	name := c.tip
	if name == "" {
		name = c.label
	}
	if c.kind == cSwatch {
		name = colourName(e.tr, c.colour)
	}
	if name == "" {
		return
	}
	keys := ""
	if c.keyN != "" && e.KeyText != nil {
		keys = e.KeyText(c.keyN, c.keyM)
	}
	if TipSpy != nil {
		TipSpy(name, keys)
	}
	pad, gap := gtx.Dp(8), gtx.Dp(12)
	w := e.textW(gtx, th, name, ctlSp) + 2*pad
	if keys != "" {
		w += gap + e.textW(gtx, th, keys, ctlSp)
	}
	h := gtx.Dp(24)
	r := e.tipR
	box := image.Rect(r.Min.X, r.Max.Y+gtx.Dp(4), r.Min.X+w, r.Max.Y+gtx.Dp(4)+h)
	if box.Max.Y > size.Y {
		box = box.Sub(image.Pt(0, h+r.Dy()+gtx.Dp(8)))
	}
	if e.tipSide {
		// A palette at the left edge: the tooltip goes right of the
		// control.
		box = image.Rect(r.Max.X+gtx.Dp(6), r.Min.Y+(r.Dy()-h)/2, r.Max.X+gtx.Dp(6)+w, r.Min.Y+(r.Dy()-h)/2+h)
	}
	if box.Max.X > size.X {
		box = box.Sub(image.Pt(min(box.Max.X-size.X, box.Min.X), 0))
	}
	m := op.Record(gtx.Ops)
	kit.Card(gtx.Ops, gtx, box)
	ty := box.Min.Y + (h-gtx.Sp(14))/2
	text(gtx, th, name, image.Pt(box.Min.X+pad, ty), colText(), ctlSp)
	if keys != "" {
		text(gtx, th, keys, image.Pt(box.Max.X-pad-e.textW(gtx, th, keys, ctlSp), ty), colDim(), ctlSp)
	}
	op.Defer(gtx.Ops, m.Stop())
}

// TipSpy, when set (tests only), sees every tooltip drawn: its name and keys.
var TipSpy func(name, keys string)

// wrapLabel breaks s at its spaces into lines that fit in w pixels; a single
// word wider than w stays on a line of its own.
func (e *Editor) wrapLabel(gtx layout.Context, th *material.Theme, s string, w int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		try := word
		if line != "" {
			try = line + " " + word
		}
		if line != "" && e.textW(gtx, th, try, ctlSp) > w {
			lines = append(lines, line)
			line = word
			continue
		}
		line = try
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
