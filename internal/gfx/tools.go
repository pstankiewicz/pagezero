package gfx

import "strings"

// maxCoord bounds tool coordinates so hostile input cannot make a tool loop
// for ever.
const maxCoord = 1 << 14

// Rect is a pixel rectangle (X, Y, width, height).
type Rect struct{ X, Y, W, H int }

// NewRect is the rectangle between two corners, inclusive, in any order.
func NewRect(x0, y0, x1, y1 int) Rect {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	return Rect{x0, y0, x1 - x0 + 1, y1 - y0 + 1}
}

// Full is the rectangle of the whole canvas.
func Full(c Canvas) Rect {
	w, h := c.Size()
	return Rect{0, 0, w, h}
}

func (r Rect) valid(c Canvas) bool {
	w, h := c.Size()
	return r.W > 0 && r.H > 0 && r.X >= 0 && r.Y >= 0 && r.X+r.W <= w && r.Y+r.H <= h
}

func coordsOK(v ...int) bool {
	for _, n := range v {
		if n < -maxCoord || n > maxCoord {
			return false
		}
	}
	return true
}

// LinePoints are the pixels of a line (Bresenham), ported from the plugin.
func LinePoints(x0, y0, x1, y1 int) [][2]int {
	if !coordsOK(x0, y0, x1, y1) {
		return nil
	}
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	var out [][2]int
	x, y := x0, y0
	for {
		out = append(out, [2]int{x, y})
		if x == x1 && y == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x += sx
		}
		if e2 <= dx {
			err += dx
			y += sy
		}
	}
	return out
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// RectPoints are the pixels of a rectangle outline (or all of it), ported
// from the plugin.
func RectPoints(x0, y0, x1, y1 int, filled bool) [][2]int {
	if !coordsOK(x0, y0, x1, y1) {
		return nil
	}
	r := NewRect(x0, y0, x1, y1)
	var out [][2]int
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if filled || y == r.Y || y == r.Y+r.H-1 || x == r.X || x == r.X+r.W-1 {
				out = append(out, [2]int{x, y})
			}
		}
	}
	return out
}

// EllipsePoints are the pixels of the ellipse that fills the bounding box
// between two corners (midpoint algorithm, after Zingl).
func EllipsePoints(x0, y0, x1, y1 int, filled bool) [][2]int {
	if !coordsOK(x0, y0, x1, y1) {
		return nil
	}
	r := NewRect(x0, y0, x1, y1)
	a, b := r.W-1, r.H-1
	b1 := b & 1
	x0, y0 = r.X, r.Y
	x1, y1 = r.X+r.W-1, r.Y+r.H-1
	dx, dy := 4*(1-a)*b*b, 4*(b1+1)*a*a
	e := dx + dy + b1*a*a
	y0 += (b + 1) / 2
	y1 = y0 - b1
	a, b1 = 8*a*a, 8*b*b
	var pts [][2]int
	for x0 <= x1 {
		pts = append(pts, [2]int{x1, y0}, [2]int{x0, y0}, [2]int{x0, y1}, [2]int{x1, y1})
		e2 := 2 * e
		if e2 <= dy {
			y0++
			y1--
			dy += a
			e += dy
		}
		if e2 >= dx || 2*e > dy {
			x0++
			x1--
			dx += b1
			e += dx
		}
	}
	for y0-y1 < b {
		pts = append(pts, [2]int{x0 - 1, y0}, [2]int{x1 + 1, y0}, [2]int{x0 - 1, y1}, [2]int{x1 + 1, y1})
		y0++
		y1--
	}
	if !filled {
		return dedupe(pts)
	}
	// fill: every row from its leftmost to its rightmost outline pixel
	lo, hi := map[int]int{}, map[int]int{}
	for _, p := range pts {
		if l, ok := lo[p[1]]; !ok || p[0] < l {
			lo[p[1]] = p[0]
		}
		if h, ok := hi[p[1]]; !ok || p[0] > h {
			hi[p[1]] = p[0]
		}
	}
	var out [][2]int
	for y := r.Y; y < r.Y+r.H; y++ {
		if l, ok := lo[y]; ok {
			for x := l; x <= hi[y]; x++ {
				out = append(out, [2]int{x, y})
			}
		}
	}
	return out
}

func dedupe(pts [][2]int) [][2]int {
	seen := map[[2]int]bool{}
	var out [][2]int
	for _, p := range pts {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// plot sets the points that lie on the canvas with Write, so colour limits
// are checked against the final state of each cell. One undo step; on an
// error nothing changes.
func plot(c Canvas, pts [][2]int, v int) error {
	var box Rect
	n := 0
	x0, y0, x1, y1 := 0, 0, 0, 0
	for _, p := range pts {
		if !inGrid(c, p[0], p[1]) {
			continue
		}
		if n == 0 {
			x0, y0, x1, y1 = p[0], p[1], p[0], p[1]
		}
		x0, y0, x1, y1 = min(x0, p[0]), min(y0, p[1]), max(x1, p[0]), max(y1, p[1])
		n++
	}
	if n == 0 {
		return nil
	}
	box = NewRect(x0, y0, x1, y1)
	vals := readRect(c, box)
	for _, p := range pts {
		if inGrid(c, p[0], p[1]) {
			vals[(p[1]-box.Y)*box.W+p[0]-box.X] = v
		}
	}
	return c.Write(box.X, box.Y, box.W, box.H, vals)
}

// Pencil sets one pixel.
func Pencil(c Canvas, x, y, v int) error { return c.Set(x, y, v) }

// Line draws a line; parts outside the canvas are clipped.
func Line(c Canvas, x0, y0, x1, y1, v int) error {
	if !coordsOK(x0, y0, x1, y1) {
		return ErrRange
	}
	return plot(c, LinePoints(x0, y0, x1, y1), v)
}

// Rectangle draws a rectangle outline or a filled one.
func Rectangle(c Canvas, x0, y0, x1, y1, v int, filled bool) error {
	if !coordsOK(x0, y0, x1, y1) {
		return ErrRange
	}
	return plot(c, RectPoints(x0, y0, x1, y1, filled), v)
}

// Ellipse draws an ellipse in the bounding box between two corners.
func Ellipse(c Canvas, x0, y0, x1, y1, v int, filled bool) error {
	if !coordsOK(x0, y0, x1, y1) {
		return ErrRange
	}
	return plot(c, EllipsePoints(x0, y0, x1, y1, filled), v)
}

// FloodFill fills the 4-connected region of equal value around (x, y).
func FloodFill(c Canvas, x, y, v int) error {
	if !inGrid(c, x, y) {
		return ErrRange
	}
	want := c.At(x, y)
	if want == v {
		return c.Check(x, y, v)
	}
	w, h := c.Size()
	seen := make([]bool, w*h)
	var region [][2]int
	stack := [][2]int{{x, y}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !inGrid(c, p[0], p[1]) || seen[p[1]*w+p[0]] || c.At(p[0], p[1]) != want {
			continue
		}
		seen[p[1]*w+p[0]] = true
		region = append(region, p)
		stack = append(stack, [2]int{p[0] - 1, p[1]}, [2]int{p[0] + 1, p[1]},
			[2]int{p[0], p[1] - 1}, [2]int{p[0], p[1] + 1})
	}
	return plot(c, region, v)
}

// Clip is clipboard content: the values of a rectangle and the Kind of
// canvas they came from. A clip only pastes into the same Kind.
type Clip struct {
	Kind string
	W, H int
	Vals []int
}

// Copy reads a rectangle of the canvas.
func Copy(c Canvas, r Rect) (*Clip, error) {
	if !r.valid(c) {
		return nil, ErrRange
	}
	return &Clip{Kind: c.Kind(), W: r.W, H: r.H, Vals: readRect(c, r)}, nil
}

func readRect(c Canvas, r Rect) []int {
	vals := make([]int, 0, r.W*r.H)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			vals = append(vals, c.At(x, y))
		}
	}
	return vals
}

// Paste puts a clip with its top left corner at (x, y), cut at the canvas
// edges. All or nothing: a colour conflict leaves the canvas as it was.
func Paste(c Canvas, clip *Clip, x, y int) error {
	if clip == nil || clip.W <= 0 || clip.H <= 0 || len(clip.Vals) != clip.W*clip.H {
		return ErrRange
	}
	if clip.Kind != c.Kind() {
		return ErrClipType
	}
	if !coordsOK(x, y) {
		return ErrRange
	}
	cw, ch := c.Size()
	x0, y0 := max(x, 0), max(y, 0)
	x1, y1 := min(x+clip.W, cw), min(y+clip.H, ch)
	if x0 >= x1 || y0 >= y1 {
		return nil
	}
	vals := make([]int, 0, (x1-x0)*(y1-y0))
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			vals = append(vals, clip.Vals[(yy-y)*clip.W+(xx-x)])
		}
	}
	return c.Write(x0, y0, x1-x0, y1-y0, vals)
}

func transform(c Canvas, r Rect, f func(vals []int, w, h int) []int) error {
	if !r.valid(c) {
		return ErrRange
	}
	return c.Write(r.X, r.Y, r.W, r.H, f(readRect(c, r), r.W, r.H))
}

// Shift moves the content of r by (dx, dy) pixels with wrap-around: what
// leaves on one side comes back on the other. Positive dx moves right,
// positive dy down.
func Shift(c Canvas, r Rect, dx, dy int) error {
	return transform(c, r, func(v []int, w, h int) []int {
		out := make([]int, len(v))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				nx := ((x+dx)%w + w) % w
				ny := ((y+dy)%h + h) % h
				out[ny*w+nx] = v[y*w+x]
			}
		}
		return out
	})
}

// FlipH mirrors r left to right (in logical pixels, so multicolour pairs
// stay intact).
func FlipH(c Canvas, r Rect) error {
	return transform(c, r, func(v []int, w, h int) []int {
		out := make([]int, len(v))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out[y*w+w-1-x] = v[y*w+x]
			}
		}
		return out
	})
}

// FlipV mirrors r top to bottom.
func FlipV(c Canvas, r Rect) error {
	return transform(c, r, func(v []int, w, h int) []int {
		out := make([]int, len(v))
		for y := 0; y < h; y++ {
			copy(out[(h-1-y)*w:], v[y*w:(y+1)*w])
		}
		return out
	})
}

// Rotate90 turns r a quarter turn clockwise about its centre. The result is
// clipped to r (a non-square region such as a 24x21 sprite loses its corners
// and the uncovered pixels become blank: value 0, or the first colour at the
// canvas for colour canvases). It is refused (ErrNotAllowed) for
// multicolour canvases, whose pixels are twice as wide as high, and for text
// screens, where it would not turn the glyphs.
func Rotate90(c Canvas, r Rect) error {
	if c.PixelW() != 1 || strings.HasPrefix(c.Kind(), "text") {
		return ErrNotAllowed
	}
	return transform(c, r, func(v []int, w, h int) []int {
		blank := 0
		out := make([]int, len(v))
		// the rotated image is h wide and w high, centred in the w x h box
		ox, oy := (w-h)/2, (h-w)/2
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				lx, ly := x-ox, y-oy
				if lx < 0 || lx >= h || ly < 0 || ly >= w {
					out[y*w+x] = blank
					continue
				}
				out[y*w+x] = v[(h-1-lx)*w+ly]
			}
		}
		return out
	})
}

// SwapColours exchanges the values a and b inside r.
func SwapColours(c Canvas, r Rect, a, b int) error {
	return transform(c, r, func(v []int, w, h int) []int {
		out := make([]int, len(v))
		for i, x := range v {
			switch x {
			case a:
				x = b
			case b:
				x = a
			}
			out[i] = x
		}
		return out
	})
}

// Overlay is preview data for the UI: where to draw grid lines, in logical
// pixels of the canvas (a line at X is the left edge of column X).
type Overlay struct {
	Name string
	X, Y []int
}

// CharGrid is the grid of 8x8 hires-pixel character blocks (every cell of a
// text screen).
func CharGrid(c Canvas) Overlay {
	w, h := c.Size()
	sx, sy := 8/c.PixelW(), 8
	if strings.HasPrefix(c.Kind(), "text") {
		sx, sy = 1, 1
	}
	o := Overlay{Name: "char"}
	for x := 0; x <= w; x += sx {
		o.X = append(o.X, x)
	}
	for y := 0; y <= h; y += sy {
		o.Y = append(o.Y, y)
	}
	return o
}

// CellGrid is the grid of logical pixels (the colour cell is the same as the
// character block on the C64; this is the finer pixel grid editors show).
func CellGrid(c Canvas) Overlay {
	w, h := c.Size()
	o := Overlay{Name: "pixel"}
	for x := 0; x <= w; x++ {
		o.X = append(o.X, x)
	}
	for y := 0; y <= h; y++ {
		o.Y = append(o.Y, y)
	}
	return o
}

// RasterLine ties a canvas row to the PAL raster line it appears on when the
// canvas is the 200-line screen (first display line is 51).
type RasterLine struct{ Y, Line int }

// FirstDisplayLine is the PAL raster line of the first of the 25 text rows.
const FirstDisplayLine = 51

// RasterLines lists the raster line of every eighth row boundary of a
// bitmap or charset canvas, or of each row of a text screen.
func RasterLines(c Canvas) []RasterLine {
	_, h := c.Size()
	step, mult := 8, 1
	if strings.HasPrefix(c.Kind(), "text") {
		step, mult = 1, 8
	}
	var out []RasterLine
	for y := 0; y < h; y += step {
		out = append(out, RasterLine{Y: y, Line: FirstDisplayLine + y*mult})
	}
	return out
}
