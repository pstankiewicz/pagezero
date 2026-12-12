package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// The conversion of a Lucide SVG into absolute path segments: move, line,
// cubic and close, in the 24x24 view box. Arcs, circles, ellipses and
// rounded rectangles become cubic Béziers; quadratics stay quadratic.

// pt is a point of the view box.
type pt struct{ X, Y float64 }

// seg is one segment: op is 'M', 'L', 'Q', 'C' or 'Z'; pts holds 1, 1, 2
// or 3 points (none for 'Z').
type seg struct {
	op  byte
	pts []pt
}

// shape is the outline of one SVG element; fill is set for an element with
// fill="currentColor" (drawn filled as well as stroked).
type shape struct {
	segs []seg
	fill bool
}

// parseSVG reads the elements of a Lucide icon.
func parseSVG(r io.Reader) ([]shape, error) {
	d := xml.NewDecoder(r)
	var out []shape
	sawSVG := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		a := map[string]string{}
		for _, at := range se.Attr {
			a[at.Name.Local] = at.Value
		}
		num := func(k string) float64 {
			v, err := strconv.ParseFloat(strings.TrimSpace(a[k]), 64)
			if err != nil {
				return 0
			}
			return v
		}
		var segs []seg
		switch se.Name.Local {
		case "svg":
			if a["viewBox"] != "0 0 24 24" {
				return nil, fmt.Errorf("view box %q, want 0 0 24 24", a["viewBox"])
			}
			sawSVG = true
			continue
		case "path":
			segs, err = parsePath(a["d"])
			if err != nil {
				return nil, err
			}
		case "circle":
			segs = ellipse(num("cx"), num("cy"), num("r"), num("r"))
		case "ellipse":
			segs = ellipse(num("cx"), num("cy"), num("rx"), num("ry"))
		case "line":
			segs = []seg{{'M', []pt{{num("x1"), num("y1")}}}, {'L', []pt{{num("x2"), num("y2")}}}}
		case "polyline", "polygon":
			ps, err := numbers(a["points"])
			if err != nil || len(ps) < 4 || len(ps)%2 != 0 {
				return nil, fmt.Errorf("bad points %q", a["points"])
			}
			segs = append(segs, seg{'M', []pt{{ps[0], ps[1]}}})
			for i := 2; i < len(ps); i += 2 {
				segs = append(segs, seg{'L', []pt{{ps[i], ps[i+1]}}})
			}
			if se.Name.Local == "polygon" {
				segs = append(segs, seg{op: 'Z'})
			}
		case "rect":
			rx, ry := num("rx"), num("ry")
			if a["ry"] == "" {
				ry = rx
			}
			if a["rx"] == "" {
				rx = ry
			}
			segs = rect(num("x"), num("y"), num("width"), num("height"), rx, ry)
		default:
			return nil, fmt.Errorf("unsupported element <%s>", se.Name.Local)
		}
		out = append(out, shape{segs: segs, fill: a["fill"] == "currentColor"})
	}
	if !sawSVG {
		return nil, fmt.Errorf("no <svg> element")
	}
	return out, nil
}

// kappa is the length of the handles of a cubic quarter circle.
const kappa = 0.5522847498

func ellipse(cx, cy, rx, ry float64) []seg {
	kx, ky := rx*kappa, ry*kappa
	return []seg{
		{'M', []pt{{cx + rx, cy}}},
		{'C', []pt{{cx + rx, cy + ky}, {cx + kx, cy + ry}, {cx, cy + ry}}},
		{'C', []pt{{cx - kx, cy + ry}, {cx - rx, cy + ky}, {cx - rx, cy}}},
		{'C', []pt{{cx - rx, cy - ky}, {cx - kx, cy - ry}, {cx, cy - ry}}},
		{'C', []pt{{cx + kx, cy - ry}, {cx + rx, cy - ky}, {cx + rx, cy}}},
		{op: 'Z'},
	}
}

func rect(x, y, w, h, rx, ry float64) []seg {
	rx, ry = min(rx, w/2), min(ry, h/2)
	if rx <= 0 || ry <= 0 {
		return []seg{{'M', []pt{{x, y}}}, {'L', []pt{{x + w, y}}}, {'L', []pt{{x + w, y + h}}}, {'L', []pt{{x, y + h}}}, {op: 'Z'}}
	}
	kx, ky := rx*kappa, ry*kappa
	return []seg{
		{'M', []pt{{x + rx, y}}},
		{'L', []pt{{x + w - rx, y}}},
		{'C', []pt{{x + w - rx + kx, y}, {x + w, y + ry - ky}, {x + w, y + ry}}},
		{'L', []pt{{x + w, y + h - ry}}},
		{'C', []pt{{x + w, y + h - ry + ky}, {x + w - rx + kx, y + h}, {x + w - rx, y + h}}},
		{'L', []pt{{x + rx, y + h}}},
		{'C', []pt{{x + rx - kx, y + h}, {x, y + h - ry + ky}, {x, y + h - ry}}},
		{'L', []pt{{x, y + ry}}},
		{'C', []pt{{x, y + ry - ky}, {x + rx - kx, y}, {x + rx, y}}},
		{op: 'Z'},
	}
}

// pathLexer splits path data into commands and numbers. Numbers may follow
// each other without a separator ("1.5.5", "2-3").
type pathLexer struct {
	s string
	i int
}

func (l *pathLexer) skip() {
	for l.i < len(l.s) && (l.s[l.i] == ' ' || l.s[l.i] == ',' || l.s[l.i] == '\n' || l.s[l.i] == '\t' || l.s[l.i] == '\r') {
		l.i++
	}
}

// command returns the next command letter, or 0 when a number follows.
func (l *pathLexer) command() byte {
	l.skip()
	if l.i < len(l.s) {
		c := l.s[l.i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			if c != 'e' && c != 'E' {
				l.i++
				return c
			}
		}
	}
	return 0
}

func (l *pathLexer) done() bool { l.skip(); return l.i >= len(l.s) }

func (l *pathLexer) number() (float64, error) {
	l.skip()
	st := l.i
	if l.i < len(l.s) && (l.s[l.i] == '-' || l.s[l.i] == '+') {
		l.i++
	}
	dot, exp := false, false
	for l.i < len(l.s) {
		c := l.s[l.i]
		switch {
		case c >= '0' && c <= '9':
		case c == '.' && !dot && !exp:
			dot = true
		case (c == 'e' || c == 'E') && !exp:
			exp = true
			if l.i+1 < len(l.s) && (l.s[l.i+1] == '-' || l.s[l.i+1] == '+') {
				l.i++
			}
		default:
			goto end
		}
		l.i++
	}
end:
	if st == l.i {
		return 0, fmt.Errorf("number expected at %d in %q", st, l.s)
	}
	return strconv.ParseFloat(l.s[st:l.i], 64)
}

// flag reads an arc flag: one digit, which may be glued to what follows.
func (l *pathLexer) flag() (bool, error) {
	l.skip()
	if l.i < len(l.s) && (l.s[l.i] == '0' || l.s[l.i] == '1') {
		l.i++
		return l.s[l.i-1] == '1', nil
	}
	return false, fmt.Errorf("arc flag expected at %d in %q", l.i, l.s)
}

func numbers(s string) ([]float64, error) {
	l := &pathLexer{s: s}
	var out []float64
	for !l.done() {
		v, err := l.number()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// parsePath converts SVG path data into absolute segments.
func parsePath(d string) ([]seg, error) {
	l := &pathLexer{s: d}
	var out []seg
	var cur, start, lastCtl pt
	var lastOp byte
	cmd := byte(0)
	for !l.done() {
		if c := l.command(); c != 0 {
			cmd = c
		} else if cmd == 0 {
			return nil, fmt.Errorf("path %q does not start with a command", d)
		}
		rel := cmd >= 'a'
		up := cmd &^ 0x20
		var vals []float64
		need := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2, 'A': 7, 'Z': 0}[up]
		if _, ok := map[byte]bool{'M': true, 'L': true, 'H': true, 'V': true, 'C': true, 'S': true, 'Q': true, 'T': true, 'A': true, 'Z': true}[up]; !ok {
			return nil, fmt.Errorf("unknown command %q", cmd)
		}
		var large, sweep bool
		for k := 0; k < need; k++ {
			if up == 'A' && (k == 3 || k == 4) {
				f, err := l.flag()
				if err != nil {
					return nil, err
				}
				if k == 3 {
					large = f
				} else {
					sweep = f
				}
				vals = append(vals, 0)
				continue
			}
			v, err := l.number()
			if err != nil {
				return nil, err
			}
			vals = append(vals, v)
		}
		abs := func(x, y float64) pt {
			if rel {
				return pt{cur.X + x, cur.Y + y}
			}
			return pt{x, y}
		}
		switch up {
		case 'M':
			cur = abs(vals[0], vals[1])
			start = cur
			out = append(out, seg{'M', []pt{cur}})
			// Further pairs are line-tos.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			cur = abs(vals[0], vals[1])
			out = append(out, seg{'L', []pt{cur}})
		case 'H':
			x := vals[0]
			if rel {
				x += cur.X
			}
			cur = pt{x, cur.Y}
			out = append(out, seg{'L', []pt{cur}})
		case 'V':
			y := vals[0]
			if rel {
				y += cur.Y
			}
			cur = pt{cur.X, y}
			out = append(out, seg{'L', []pt{cur}})
		case 'C':
			c1, c2, e := abs(vals[0], vals[1]), abs(vals[2], vals[3]), abs(vals[4], vals[5])
			out = append(out, seg{'C', []pt{c1, c2, e}})
			lastCtl, cur = c2, e
		case 'S':
			c1 := cur
			if lastOp == 'C' || lastOp == 'S' {
				c1 = pt{2*cur.X - lastCtl.X, 2*cur.Y - lastCtl.Y}
			}
			c2, e := abs(vals[0], vals[1]), abs(vals[2], vals[3])
			out = append(out, seg{'C', []pt{c1, c2, e}})
			lastCtl, cur = c2, e
		case 'Q':
			c, e := abs(vals[0], vals[1]), abs(vals[2], vals[3])
			out = append(out, seg{'Q', []pt{c, e}})
			lastCtl, cur = c, e
		case 'T':
			c := cur
			if lastOp == 'Q' || lastOp == 'T' {
				c = pt{2*cur.X - lastCtl.X, 2*cur.Y - lastCtl.Y}
			}
			e := abs(vals[0], vals[1])
			out = append(out, seg{'Q', []pt{c, e}})
			lastCtl, cur = c, e
		case 'A':
			e := abs(vals[5], vals[6])
			out = append(out, arc(cur, e, vals[0], vals[1], vals[2], large, sweep)...)
			cur = e
		case 'Z':
			out = append(out, seg{op: 'Z'})
			cur = start
		}
		lastOp = up
	}
	return out, nil
}

// arc converts an SVG elliptical arc from p0 to p1 into cubics (the
// endpoint to centre conversion of the SVG spec, appendix B.2.4), at most
// a quarter turn each.
func arc(p0, p1 pt, rx, ry, phiDeg float64, large, sweep bool) []seg {
	if p0 == p1 {
		return nil
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		return []seg{{'L', []pt{p1}}}
	}
	phi := phiDeg * math.Pi / 180
	cs, sn := math.Cos(phi), math.Sin(phi)
	dx, dy := (p0.X-p1.X)/2, (p0.Y-p1.Y)/2
	x1 := cs*dx + sn*dy
	y1 := -sn*dx + cs*dy
	lambda := x1*x1/(rx*rx) + y1*y1/(ry*ry)
	if lambda > 1 {
		s := math.Sqrt(lambda)
		rx, ry = rx*s, ry*s
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	co := 0.0
	if den > 0 && num > 0 {
		co = math.Sqrt(num / den)
	}
	if large == sweep {
		co = -co
	}
	cx1 := co * rx * y1 / ry
	cy1 := -co * ry * x1 / rx
	cx := cs*cx1 - sn*cy1 + (p0.X+p1.X)/2
	cy := sn*cx1 + cs*cy1 + (p0.Y+p1.Y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	t1 := ang(1, 0, (x1-cx1)/rx, (y1-cy1)/ry)
	dt := ang((x1-cx1)/rx, (y1-cy1)/ry, (-x1-cx1)/rx, (-y1-cy1)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dt) / (math.Pi / 2)))
	n = max(n, 1)
	step := dt / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	point := func(t float64) pt {
		x, y := rx*math.Cos(t), ry*math.Sin(t)
		return pt{cs*x - sn*y + cx, sn*x + cs*y + cy}
	}
	deriv := func(t float64) pt {
		x, y := -rx*math.Sin(t), ry*math.Cos(t)
		return pt{cs*x - sn*y, sn*x + cs*y}
	}
	var out []seg
	t := t1
	for i := 0; i < n; i++ {
		a, b := point(t), point(t+step)
		da, db := deriv(t), deriv(t+step)
		c1 := pt{a.X + k*da.X, a.Y + k*da.Y}
		c2 := pt{b.X - k*db.X, b.Y - k*db.Y}
		if i == n-1 {
			b = p1 // exactly the end point
		}
		out = append(out, seg{'C', []pt{c1, c2, b}})
		t += step
	}
	return out
}
