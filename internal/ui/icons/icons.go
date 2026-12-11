// Package icons draws the Lucide icons PageZero embeds (tools/lucide
// generates lucide.go from the vendored SVG files in third_party/lucide).
// An icon is drawn from its path data at any size, with Lucide's stroke of
// 2 units in a 24 unit box, round caps and joins, so it is crisp at 1x and
// 2x alike.
package icons

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Icon names an embedded icon; None draws nothing.
type Icon uint16

// iconData is one icon: its ops ('S' or 'F' start a stroked or filled
// shape; 'M', 'L', 'Q', 'C', 'Z' are path segments with 1, 1, 2, 3 and 0
// points) and its coordinates, n int16 values from off in coords, in
// 1/1000 of a view box unit.
type iconData struct {
	name   string
	ops    string
	off, n int
}

// viewBox is the size of Lucide's design grid; strokeW its stroke width.
const (
	viewBox = 24
	strokeW = 2
	scale   = 1000
)

// Name returns the Lucide name of the icon ("" for None or an unknown one).
func (ic Icon) Name() string {
	if int(ic) >= len(table) {
		return ""
	}
	return table[ic].name
}

// All returns every embedded icon.
func All() []Icon {
	out := make([]Icon, 0, len(table)-1)
	for i := 1; i < len(table); i++ {
		out = append(out, Icon(i))
	}
	return out
}

// ByName returns the icon with the Lucide name, or None.
func ByName(n string) Icon {
	for i := 1; i < len(table); i++ {
		if table[i].name == n {
			return Icon(i)
		}
	}
	return None
}

// Draw paints the icon in the square r (window pixels of the current
// transform) in the colour c. The stroke is 2/24 of the size, at least one
// pixel.
func Draw(ops *op.Ops, ic Icon, r image.Rectangle, c color.NRGBA) {
	DrawStroke(ops, ic, r, c, 0)
}

// DrawStroke is Draw with a stroke width in pixels (0: Lucide's 2/24 of
// the size).
func DrawStroke(ops *op.Ops, ic Icon, r image.Rectangle, c color.NRGBA, width float32) {
	if ic == None || int(ic) >= len(table) || r.Empty() {
		return
	}
	size := float32(min(r.Dx(), r.Dy()))
	if width <= 0 {
		width = max(size*strokeW/viewBox, 1)
	}
	// Square and centred in r.
	ox := float32(r.Min.X) + (float32(r.Dx())-size)/2
	oy := float32(r.Min.Y) + (float32(r.Dy())-size)/2
	k := size / viewBox / scale
	d := table[ic]
	cs := coords[d.off : d.off+d.n]
	pt := func(i int) f32.Point {
		return f32.Pt(ox+float32(cs[2*i])*k, oy+float32(cs[2*i+1])*k)
	}
	var stroke clip.Path
	stroke.Begin(ops)
	hasFill := false
	n := 0 // the next point
	for i := 0; i < len(d.ops); i++ {
		switch o := d.ops[i]; o {
		case 'S':
		case 'F':
			hasFill = true
		default:
			seg(&stroke, o, pt, n)
			n += pointsOf(o)
		}
	}
	paint.FillShape(ops, c, clip.Stroke{Path: stroke.End(), Width: width}.Op())
	if hasFill {
		// The filled shapes again, as outlines.
		var p clip.Path
		p.Begin(ops)
		n = 0
		filling := false
		for i := 0; i < len(d.ops); i++ {
			switch o := d.ops[i]; o {
			case 'S':
				filling = false
			case 'F':
				filling = true
			default:
				if filling {
					seg(&p, o, pt, n)
				}
				n += pointsOf(o)
			}
		}
		paint.FillShape(ops, c, clip.Outline{Path: p.End()}.Op())
	}
}

func pointsOf(o byte) int {
	switch o {
	case 'M', 'L':
		return 1
	case 'Q':
		return 2
	case 'C':
		return 3
	}
	return 0
}

func seg(p *clip.Path, o byte, pt func(int) f32.Point, n int) {
	switch o {
	case 'M':
		p.MoveTo(pt(n))
	case 'L':
		p.LineTo(pt(n))
	case 'Q':
		p.QuadTo(pt(n), pt(n+1))
	case 'C':
		p.CubeTo(pt(n), pt(n+1), pt(n+2))
	case 'Z':
		p.Close()
	}
}

// Bounds returns the box of the icon's points (control points included) in
// view box units, for tests.
func Bounds(ic Icon) (minX, minY, maxX, maxY float32, ok bool) {
	if ic == None || int(ic) >= len(table) {
		return 0, 0, 0, 0, false
	}
	d := table[ic]
	cs := coords[d.off : d.off+d.n]
	if len(cs) < 2 {
		return 0, 0, 0, 0, false
	}
	minX, minY, maxX, maxY = 1e9, 1e9, -1e9, -1e9
	for i := 0; i+1 < len(cs); i += 2 {
		x, y := float32(cs[i])/scale, float32(cs[i+1])/scale
		minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
	}
	return minX, minY, maxX, maxY, true
}
