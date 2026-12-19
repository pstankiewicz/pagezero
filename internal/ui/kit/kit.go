// Package kit paints the controls of the window from the design tokens of
// the active theme (package theme): the boxes of buttons in all their
// variants and states, check boxes, segmented controls and rounded
// surfaces. It holds no state and draws no text, so the shell (package ui)
// and the graphics editors (package gfxed) share one look while each draws
// labels in its own font.
//
// Nothing here keeps time: a control that fades its hover or press (package
// motion) passes how far the fade is (Look.HoverT, Look.PressT), and an
// idle window draws nothing.
package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
)

// Variant is the kind of a button.
type Variant uint8

const (
	// Secondary is a raised box with a border: most buttons.
	Secondary Variant = iota
	// Primary is the main action of a group: the accent fill.
	Primary
	// Ghost has no box until the pointer is over it: toolbars, close
	// buttons, icon buttons in rows.
	Ghost
	// Toggle is Secondary while off and the accent fill while on.
	Toggle
	// Danger is the action that loses work or data (delete, discard): the
	// theme's Error colour as the fill.
	Danger
)

// Size is the size of a button.
type Size uint8

const (
	// Regular buttons are 28 dp high: dialogs, bars.
	Regular Size = iota
	// Small buttons are 22 dp high: docks, panels, toolbars.
	Small
)

// Heights and paddings of the sizes, in dp.
const (
	RegularH  unit.Dp = 28
	SmallH    unit.Dp = 22
	RegularPx unit.Dp = 12 // the space left and right of a label
	SmallPx   unit.Dp = 8
	IconGap   unit.Dp = 6 // between an icon and its label
	RegularIc unit.Dp = 16
	SmallIc   unit.Dp = 14
)

// Height is the height of a button of the size, in pixels.
func Height(gtx layout.Context, s Size) int {
	if s == Small {
		return gtx.Dp(SmallH)
	}
	return gtx.Dp(RegularH)
}

// PadX is the space left and right of a label, in pixels.
func PadX(gtx layout.Context, s Size) int {
	if s == Small {
		return gtx.Dp(SmallPx)
	}
	return gtx.Dp(RegularPx)
}

// IconSize is the size of the icon of a button, in pixels.
func IconSize(gtx layout.Context, s Size) int {
	if s == Small {
		return gtx.Dp(SmallIc)
	}
	return gtx.Dp(RegularIc)
}

// Radius is the corner radius of a button of the size, in pixels.
func Radius(gtx layout.Context, s Size) int {
	if s == Small {
		return gtx.Dp(theme.RadiusButton - 2)
	}
	return gtx.Dp(theme.RadiusButton)
}

// Look is everything that decides how a button's box looks.
type Look struct {
	Variant  Variant
	Size     Size
	On       bool // a Toggle that is on
	Disabled bool
	Hover    bool // the pointer is over it
	Pressed  bool // held down
	Focused  bool // has the keyboard: drawn with the focus ring
	// Eased says that HoverT and PressT, not Hover and Pressed, give the
	// fill: how far (0 to 1) the fade towards the hovered and the pressed
	// fill is (package motion).
	Eased          bool
	HoverT, PressT float32
}

// Colors returns the fill, the colour of the label and icon, and the
// border of a button (a zero alpha: none).
func Colors(l Look) (bg, fg, border color.NRGBA) {
	t := theme.Active()
	primary := l.Variant == Primary || l.Variant == Toggle && l.On
	switch {
	case l.Disabled && primary:
		bg = theme.Mix(t.Raised, t.AccentFill, 0.35)
		return bg, disabledFg(t, bg), color.NRGBA{}
	case l.Disabled && l.Variant == Danger:
		bg = theme.Mix(t.Raised, t.Error, 0.35)
		return bg, disabledFg(t, bg), color.NRGBA{}
	case l.Disabled && l.Variant == Ghost:
		return color.NRGBA{}, disabledFg(t, t.Base, t.Chrome, t.Raised, t.Overlay), color.NRGBA{}
	case l.Disabled:
		return t.Raised, disabledFg(t, t.Raised), t.Border
	case primary:
		// Hover and press move the fill away from the label's colour, so
		// the label only gets easier to read.
		bg = t.AccentFill
		if l.Pressed {
			bg = theme.Mix(t.AccentFill, awayFrom(t.OnAccent), 0.24)
		} else if l.Hover {
			bg = theme.Mix(t.AccentFill, awayFrom(t.OnAccent), 0.12)
		}
		return bg, t.OnAccent, color.NRGBA{}
	case l.Variant == Danger:
		fg = OnFill(t.Error)
		bg = t.Error
		if l.Pressed {
			bg = theme.Mix(t.Error, awayFrom(fg), 0.24)
		} else if l.Hover {
			bg = theme.Mix(t.Error, awayFrom(fg), 0.12)
		}
		return bg, fg, color.NRGBA{}
	case l.Variant == Ghost:
		switch {
		case l.Pressed:
			bg = t.Pressed
		case l.Hover:
			bg = t.Hover
		}
		return bg, t.Text, color.NRGBA{}
	}
	bg = t.Raised
	switch {
	case l.Pressed:
		bg = t.Pressed
	case l.Hover:
		bg = t.Hover
	}
	return bg, t.Text, t.Border
}

// DisabledMin is the contrast a disabled button's label keeps against its
// fill: WCAG exempts disabled controls, but a label that cannot be read
// cannot be told from an empty box (audit 44, R1).
const DisabledMin = 3.0

// disabledFg is the disabled label colour: TextDisabled, moved towards Text
// in small steps until it has DisabledMin against every background.
func disabledFg(t *theme.Theme, bgs ...color.NRGBA) color.NRGBA {
	ok := func(c color.NRGBA) bool {
		for _, b := range bgs {
			if theme.Contrast(c, b) < DisabledMin {
				return false
			}
		}
		return true
	}
	if ok(t.TextDisabled) {
		return t.TextDisabled
	}
	for f := 0.05; f < 1; f += 0.05 {
		if c := theme.Mix(t.TextDisabled, t.Text, f); ok(c) {
			return c
		}
	}
	// Text itself is too close to this fill (a light theme's danger tint):
	// go on to black or white, whichever reads better.
	end := color.NRGBA{A: 0xff}
	if theme.Contrast(color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, bgs[0]) > theme.Contrast(end, bgs[0]) {
		end = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	}
	for f := 0.05; f < 1; f += 0.05 {
		if c := theme.Mix(t.Text, end, f); ok(c) {
			return c
		}
	}
	return end
}

// PaintButton draws the box of a button at r (current transform) and
// returns the colour of its label and icon.
func PaintButton(ops *op.Ops, gtx layout.Context, r image.Rectangle, l Look) color.NRGBA {
	bg, fg, border := Colors(l)
	if l.Eased && !l.Disabled {
		bg = EasedFill(l)
	}
	rad := Radius(gtx, l.Size)
	if border.A != 0 {
		FillRRect(ops, r, rad, border)
		if bg.A != 0 {
			FillRRect(ops, r.Inset(1), max(rad-1, 0), bg)
		}
	} else if bg.A != 0 {
		FillRRect(ops, r, rad, bg)
	}
	if l.Focused {
		FocusRing(ops, gtx, r, rad)
	}
	return fg
}

// EasedFill is the fill of a button whose hover and press fade: the fill
// at rest, moved HoverT of the way to the hovered fill and from there
// PressT of the way to the pressed one.
func EasedFill(l Look) color.NRGBA {
	l.Hover, l.Pressed = false, false
	rest, _, _ := Colors(l)
	l.Hover = true
	hov, _, _ := Colors(l)
	l.Hover, l.Pressed = false, true
	prs, _, _ := Colors(l)
	return Lerp(Lerp(rest, hov, l.HoverT), prs, l.PressT)
}

// Lerp blends a towards b by t (0 to 1), alpha included; a transparent
// end takes the colour of the other, so a fill fades in rather than
// through black.
func Lerp(a, b color.NRGBA, t float32) color.NRGBA {
	switch {
	case t <= 0:
		return a
	case t >= 1:
		return b
	}
	if a.A == 0 {
		a.R, a.G, a.B = b.R, b.G, b.B
	}
	if b.A == 0 {
		b.R, b.G, b.B = a.R, a.G, a.B
	}
	m := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: m(a.A, b.A)}
}

// FocusRing draws the ring of the control that has the keyboard around r.
func FocusRing(ops *op.Ops, gtx layout.Context, r image.Rectangle, rad int) {
	w := max(gtx.Dp(theme.FocusRing), 1)
	Ring(ops, r.Inset(-w/2-1), rad+w/2+1, float32(w), theme.Active().Focus)
}

// FillRRect fills r with rounded corners of radius rad.
func FillRRect(ops *op.Ops, r image.Rectangle, rad int, c color.NRGBA) {
	if r.Empty() || c.A == 0 {
		return
	}
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	paint.FillShape(ops, c, clip.UniformRRect(r, rad).Op(ops))
}

// Ring strokes the outline of r with rounded corners.
func Ring(ops *op.Ops, r image.Rectangle, rad int, width float32, c color.NRGBA) {
	if r.Empty() || c.A == 0 {
		return
	}
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	paint.FillShape(ops, c, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(ops), Width: width}.Op())
}

// Card draws a floating surface (a menu, a dialog, a tooltip): the Overlay
// fill with a border and rounded corners.
func Card(ops *op.Ops, gtx layout.Context, r image.Rectangle) {
	t := theme.Active()
	rad := gtx.Dp(theme.RadiusCard)
	FillRRect(ops, r, rad, t.Border)
	FillRRect(ops, r.Inset(1), max(rad-1, 0), t.Overlay)
}

// CheckLook is the state of a check box.
type CheckLook struct {
	Checked, Disabled, Hover, Focused bool
}

// CheckSize is the side of a check box, in dp.
const CheckSize unit.Dp = 14

// PaintCheck draws a check box in the square r: a rounded box, filled with
// the accent and a check mark when checked.
func PaintCheck(ops *op.Ops, gtx layout.Context, r image.Rectangle, l CheckLook) {
	t := theme.Active()
	rad := gtx.Dp(theme.RadiusSmall)
	switch {
	case l.Checked:
		fill := t.AccentFill
		if l.Disabled {
			fill = theme.Mix(t.Raised, t.AccentFill, 0.35)
		} else if l.Hover {
			fill = theme.Mix(t.AccentFill, awayFrom(t.OnAccent), 0.12)
		}
		FillRRect(ops, r, rad, fill)
		mark := t.OnAccent
		if l.Disabled {
			mark = t.TextDisabled
		}
		icons.DrawStroke(ops, icons.Check, r.Inset(max(r.Dx()/8, 1)), mark, max(float32(r.Dx())/7, 1.2))
	default:
		edge := t.TextSecondary
		if l.Disabled {
			edge = t.TextDisabled
		} else if l.Hover {
			edge = t.Focus
		}
		FillRRect(ops, r, rad, edge)
		FillRRect(ops, r.Inset(max(gtx.Dp(1), 1)), max(rad-1, 0), t.Base)
	}
	if l.Focused {
		FocusRing(ops, gtx, r, rad)
	}
}

// Segment is the look of one part of a segmented control.
type Segment struct {
	Selected, Hover, Disabled bool
	// Eased says that HoverT (0 to 1, package motion), not Hover, gives
	// the hover fill.
	Eased  bool
	HoverT float32
}

// PaintSegments draws the frame of a segmented control at r and the fills
// of its parts, whose rectangles are given; it returns the colour of each
// part's label.
func PaintSegments(ops *op.Ops, gtx layout.Context, r image.Rectangle, parts []image.Rectangle, looks []Segment, dst []color.NRGBA) []color.NRGBA {
	t := theme.Active()
	rad := gtx.Dp(theme.RadiusButton)
	FillRRect(ops, r, rad, t.Border)
	FillRRect(ops, r.Inset(1), max(rad-1, 0), t.Raised)
	in := max(gtx.Dp(2), 1)
	for i, p := range parts {
		l := looks[i]
		fg := t.Text
		switch {
		case l.Disabled:
			fg = t.TextDisabled
		case l.Selected:
			FillRRect(ops, p.Inset(in), max(rad-in, 0), t.AccentFill)
			fg = t.OnAccent
		case l.Eased && l.HoverT > 0:
			FillRRect(ops, p.Inset(in), max(rad-in, 0), Lerp(color.NRGBA{}, t.Hover, l.HoverT))
		case !l.Eased && l.Hover:
			FillRRect(ops, p.Inset(in), max(rad-in, 0), t.Hover)
		}
		dst = append(dst, fg)
	}
	return dst
}

// OnFill is the label colour for a fill: black or white, whichever has the
// higher contrast with it (at least 4.58:1 for any fill).
func OnFill(c color.NRGBA) color.NRGBA {
	black, white := color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if theme.Contrast(c, black) >= theme.Contrast(c, white) {
		return black
	}
	return white
}

// awayFrom is black for a light colour and white for a dark one.
func awayFrom(c color.NRGBA) color.NRGBA {
	if theme.Luminance(c) > 0.4 {
		return color.NRGBA{A: 0xff}
	}
	return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
}
