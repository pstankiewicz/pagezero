package gfxed

import (
	"errors"
	"image"

	"pagezero/internal/gfx"
)

// FLITarget is a mode a picture of the FLI family can be made in.
type FLITarget int

// The modes of FLITarget.
const (
	TargetAFLI FLITarget = iota
	TargetFLI
	TargetIFLI
	TargetNUFLI
)

const picW, picH = 320, 200

// Target is the FLI mode of an FLI or NUFLI editor.
func (e *Editor) Target() (FLITarget, bool) {
	switch e.Kind {
	case KindNUFLI:
		return TargetNUFLI, true
	case KindFLI:
		switch e.fl.Mode() {
		case gfx.AFLI:
			return TargetAFLI, true
		case gfx.FLIMulti:
			return TargetFLI, true
		}
		return TargetIFLI, true
	}
	return 0, false
}

// Colours320 returns the colours of the picture the editor holds as 320x200
// hires pixels (multicolour pixels doubled; the first frame of IFLI), and
// the colour most used, for pictures that have one background.
func (e *Editor) Colours320() ([]uint8, error) {
	switch e.Kind {
	case KindFLI:
		return e.fl.Render(0), nil
	case KindNUFLI:
		return e.nf.Render(), nil
	case KindBitmap:
		return BitmapColours(e.bm), nil
	}
	return nil, errors.New("not a picture with colours")
}

// BitmapColours returns the colours of a bitmap as 320x200 hires pixels.
func BitmapColours(bm *gfx.Bitmap) []uint8 {
	out := make([]uint8, picW*picH)
	pw := bm.PixelW()
	w, h := bm.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := uint8(max(bm.At(x, y), 0))
			for k := 0; k < pw; k++ {
				out[y*picW+x*pw+k] = c
			}
		}
	}
	return out
}

// topColours returns the three colours that most pixels have, most first;
// the missing ones are filled with colours not used yet.
func topColours(img []uint8) [3]uint8 {
	var n [16]int
	for _, c := range img {
		n[c&15]++
	}
	var out [3]uint8
	used := [16]bool{}
	for i := range out {
		best := -1
		for c := range n {
			if !used[c] && (best < 0 || n[c] > n[best]) {
				best = c
			}
		}
		used[best] = true
		out[i] = uint8(best)
	}
	return out
}

// commonColour is the colour that most pixels have.
func commonColour(img []uint8) uint8 {
	var n [16]int
	for _, c := range img {
		n[c&15]++
	}
	best := 0
	for c := range n {
		if n[c] > n[best] {
			best = c
		}
	}
	return uint8(best)
}

// halve takes the left pixel of every pair: a 320x200 picture as 160x200.
func halve(img []uint8) []uint8 {
	out := make([]uint8, picW/2*picH)
	for y := 0; y < picH; y++ {
		for x := 0; x < picW/2; x++ {
			out[y*(picW/2)+x] = img[y*picW+2*x]
		}
	}
	return out
}

// NewFromFLIFrames makes an editor of an AFLI, FLI or IFLI picture from the
// colours of each frame (320x200 for AFLI, 160x200 otherwise) as the
// quantizer of the converter chooses them. The conflicts are the places that
// could not be placed (the bug columns, or colour RAM colours that two
// frames cannot share); they are marked until the first edit.
func NewFromFLIFrames(tr Translator, t FLITarget, frames [][]uint8, bg uint8) (*Editor, []gfx.Conflict, error) {
	var mode gfx.FLIMode
	switch t {
	case TargetAFLI:
		mode = gfx.AFLI
	case TargetFLI:
		mode = gfx.FLIMulti
	case TargetIFLI:
		mode = gfx.IFLI
	default:
		return nil, nil, gfx.ErrRange
	}
	f, bad, err := gfx.FLIFromColours(mode, frames, bg)
	if err != nil {
		return nil, nil, err
	}
	ed, err := NewEditor(tr, f)
	if err != nil {
		return nil, nil, err
	}
	ed.marks = bad
	return ed, bad, nil
}

// NewFromColours makes an editor of the FLI family from a 320x200 picture of
// colours, as far as the mode can hold it. The conflicts are the places that
// could not keep their colours (they are left empty, and marked in the
// editor until the first edit).
func NewFromColours(tr Translator, t FLITarget, img []uint8) (*Editor, []gfx.Conflict, error) {
	if len(img) != picW*picH {
		return nil, nil, gfx.ErrRange
	}
	bg := commonColour(img)
	var model any
	var bad []gfx.Conflict
	switch t {
	case TargetAFLI:
		f, c, err := gfx.FLIFromColours(gfx.AFLI, [][]uint8{img}, 0)
		if err != nil {
			return nil, nil, err
		}
		model, bad = f, c
	case TargetFLI, TargetIFLI:
		mode, frames := gfx.FLIMulti, 1
		if t == TargetIFLI {
			mode, frames = gfx.IFLI, 2
		}
		half := halve(img)
		imgs := make([][]uint8, frames)
		for i := range imgs {
			imgs[i] = half
		}
		f, c, err := gfx.FLIFromColours(mode, imgs, bg)
		if err != nil {
			return nil, nil, err
		}
		model, bad = f, c
	case TargetNUFLI:
		// A NUFLI editor never changes colours: the three most used ones
		// become the paper, the ink and the colour under the sprites.
		top := topColours(img)
		n := gfx.NewNUFLI(top[1], top[0], top[2])
		for y := 0; y < picH; y++ {
			for x := 0; x < picW; x++ {
				v := int(img[y*picW+x])
				if n.At(x, y) == v {
					continue
				}
				if err := n.Set(x, y, v); err != nil {
					c := &gfx.Conflict{}
					if !asConflict(err, c) {
						*c = gfx.Conflict{CellX: x >> 3, CellY: y, Want: uint8(v)}
					}
					bad = append(bad, *c)
				}
			}
		}
		n.ClearHistory()
		model = n
	default:
		return nil, nil, gfx.ErrRange
	}
	ed, err := NewEditor(tr, model)
	if err != nil {
		return nil, nil, err
	}
	ed.marks = bad
	return ed, bad, nil
}

func asConflict(err error, into *gfx.Conflict) bool {
	if c, ok := err.(*gfx.Conflict); ok {
		*into = *c
		return true
	}
	return false
}

// ConvertTo makes a new editor of the picture in another mode of the FLI
// family; this editor is not changed. A conversion to a mode with fewer
// colours per cell leaves the cells that do not fit empty and returns where
// they are; a hires to multicolour conversion keeps the left pixel of every
// pair, and an IFLI picture is converted from its first frame.
func (e *Editor) ConvertTo(t FLITarget) (*Editor, []gfx.Conflict, error) {
	if cur, ok := e.Target(); ok && cur == t {
		return nil, nil, errors.New("the picture already has that mode")
	}
	img, err := e.Colours320()
	if err != nil {
		return nil, nil, err
	}
	ed, bad, err := NewFromColours(e.tr, t, img)
	if err != nil {
		return nil, nil, err
	}
	ed.pal, ed.palIdx = e.pal, e.palIdx
	return ed, bad, nil
}

// Marks returns the places a conversion could not keep.
func (e *Editor) Marks() []gfx.Conflict { return e.marks }

// markRect is the part of the canvas a place that did not convert covers, in
// logical pixels.
func (e *Editor) markRect(c gfx.Conflict) image.Rectangle {
	switch {
	case e.Kind == KindNUFLI:
		return image.Rect(c.CellX*8, c.CellY, c.CellX*8+8, c.CellY+1)
	case e.Kind == KindFLI && e.fl.Mode() == gfx.AFLI:
		y := c.CellY / 8 * 8
		return image.Rect(c.CellX*8, y, c.CellX*8+8, y+8)
	case e.Kind == KindFLI:
		return image.Rect(c.CellX*4, c.CellY*8, c.CellX*4+4, c.CellY*8+8)
	}
	return image.Rectangle{}
}

// MarkCount is the number of places a conversion could not keep.
func (e *Editor) MarkCount() int { return len(e.marks) }

// StepMark moves to the next (d > 0) or the earlier (d < 0) place a
// conversion could not keep, wrapping around, and scrolls the picture so it
// is in view. It reports false when nothing is marked.
func (e *Editor) StepMark(d int) bool {
	n := len(e.marks)
	if n == 0 {
		return false
	}
	i := e.markShown - 1 // the one shown before; -1 for none
	if d >= 0 {
		i = (i + 1) % n
	} else {
		i = (i - 1 + 2*n) % n
	}
	e.markShown = i + 1
	m := e.marks[i]
	r := e.markRect(m)
	uw, uh := e.unit()
	z := e.Zoom()
	vp := e.layout.canvas
	e.panX = max((r.Min.X+r.Max.X)*uw*z/2-vp.Dx()/2, 0)
	e.panY = max((r.Min.Y+r.Max.Y)*uh*z/2-vp.Dy()/2, 0)
	e.msg = e.tr.TF("gfx_mark_at", map[string]any{"I": i + 1, "N": n, "X": m.CellX, "Y": m.CellY})
	e.rev++
	return true
}

// currentMark is the place StepMark showed last, when it is still marked.
func (e *Editor) currentMark() (gfx.Conflict, bool) {
	if e.markShown < 1 || e.markShown > len(e.marks) {
		return gfx.Conflict{}, false
	}
	return e.marks[e.markShown-1], true
}
