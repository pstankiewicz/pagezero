package ide

import "image"

// ScreenRect is a rectangle in the screen coordinates of the platform, the
// ones the window system places windows in: points on macOS, physical pixels
// on Windows and X11, y down. They are kept as they are, not in dp: the
// screens' work areas come in the same coordinates, so the check on the way
// back is exact, while a dp position would need the scale of each monitor,
// which differs between monitors on Windows (mixed DPI) and makes no single
// dp layout of the virtual screen.
type ScreenRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// maxScreenCoord bounds a coordinate read from session.json; a bigger one is
// damage, not a screen.
const maxScreenCoord = 1 << 20

// NewScreenRect is r as a ScreenRect; nil when r is empty or out of bounds.
func NewScreenRect(r image.Rectangle) *ScreenRect {
	sr := &ScreenRect{X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy()}
	if !sr.valid() {
		return nil
	}
	return sr
}

func (r *ScreenRect) valid() bool {
	if r == nil || r.W <= 0 || r.H <= 0 || r.W > maxScreenCoord || r.H > maxScreenCoord {
		return false
	}
	return r.X >= -maxScreenCoord && r.X <= maxScreenCoord && r.Y >= -maxScreenCoord && r.Y <= maxScreenCoord
}

// Rect is r as an image.Rectangle; empty when r is nil or damaged.
func (r *ScreenRect) Rect() image.Rectangle {
	if !r.valid() {
		return image.Rectangle{}
	}
	return image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H)
}

// PlaceWindow gives the outer top-left corner to open the window at, from
// the frame it had at the last close and the work areas of the screens now.
// It is false, leaving the place to the system, when nothing was saved or
// when the saved frame is not mostly (at least half of it) inside one work
// area: the monitor is gone or its resolution changed. Otherwise the frame
// is moved into that work area as far as it fits, so the title bar is never
// off-screen. The work area saved with the frame wins a tie, being the same
// monitor.
func PlaceWindow(w *WindowState, areas []image.Rectangle) (image.Point, bool) {
	if w == nil {
		return image.Point{}, false
	}
	f := w.Frame.Rect()
	if f.Empty() {
		return image.Point{}, false
	}
	saved := w.WorkArea.Rect()
	var best image.Rectangle
	var bestOverlap int64
	for _, a := range areas {
		if a.Empty() {
			continue
		}
		in := f.Intersect(a)
		o := int64(in.Dx()) * int64(in.Dy())
		if o > bestOverlap || o == bestOverlap && o > 0 && a == saved {
			best, bestOverlap = a, o
		}
	}
	if bestOverlap == 0 || 2*bestOverlap < int64(f.Dx())*int64(f.Dy()) {
		return image.Point{}, false
	}
	return image.Pt(fitSpan(f.Min.X, f.Dx(), best.Min.X, best.Max.X), fitSpan(f.Min.Y, f.Dy(), best.Min.Y, best.Max.Y)), true
}

// fitSpan moves a span of length n starting at p into [lo, hi), keeping its
// start inside when it is longer than that.
func fitSpan(p, n, lo, hi int) int {
	p = min(p, hi-n)
	return max(p, lo)
}
