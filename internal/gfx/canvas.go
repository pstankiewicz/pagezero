package gfx

// Canvas is what the drawing tools see: a grid of logical pixels with a
// value each. See the package doc for what a value means per model.
type Canvas interface {
	// Kind names the data type; clipboards only paste into the same Kind.
	Kind() string
	// Size is the grid size in logical pixels (multicolour pixels are one
	// logical pixel).
	Size() (w, h int)
	// PixelW is the screen width of a logical pixel in hires pixels (2 for
	// multicolour).
	PixelW() int
	// At is the value at (x, y), or -1 outside the grid.
	At(x, y int) int
	// Check says whether Set(x, y, v) would work: nil, ErrRange, a
	// *Conflict (colour limit of the cell) or a *ConstraintError.
	Check(x, y, v int) error
	// Set changes one pixel.
	Set(x, y, v int) error
	// Write replaces the w*h values at (x, y) (row by row) all or nothing:
	// the colour limits are checked against the final state of each cell.
	Write(x, y, w, h int, vals []int) error
	// Begin, End and Abort group edits into one undo step (Abort reverts
	// the group).
	Begin()
	End()
	Abort()
}

// inGrid reports whether (x, y) is inside the canvas.
func inGrid(c Canvas, x, y int) bool {
	w, h := c.Size()
	return x >= 0 && y >= 0 && x < w && y < h
}

// writeEach is Write for canvases without cross-pixel constraints.
func writeEach(c Canvas, x, y, w, h int, vals []int) error {
	if w < 0 || h < 0 || len(vals) != w*h {
		return ErrRange
	}
	cw, ch := c.Size()
	if x < 0 || y < 0 || x+w > cw || y+h > ch {
		return ErrRange
	}
	for i, v := range vals {
		if err := c.Check(x+i%w, y+i/w, v); err != nil {
			return err
		}
	}
	c.Begin()
	for i, v := range vals {
		if err := c.Set(x+i%w, y+i/w, v); err != nil {
			c.Abort()
			return err
		}
	}
	c.End()
	return nil
}
