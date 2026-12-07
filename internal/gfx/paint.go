package gfx

// Edit is one byte a paint changed: in Part at Off, from Old to New.
type Edit struct {
	Part     Part
	Off      int
	Old, New byte
}

// Painter is a model whose pixels can be painted one at a time, the model
// choosing what to change: Paint sets pixel (x, y) to colour v by changing
// the fewest bits and colour slots that give the pixel that colour while
// every other pixel keeps its own, as one undo step, and returns the bytes it
// changed. PaintPreview finds the same change without making it. When no such
// change exists both refuse with an error that names the rule (a
// *ConstraintError or a *Conflict) and change nothing.
type Painter interface {
	Paint(x, y, v int) ([]Edit, error)
	PaintPreview(x, y, v int) ([]Edit, error)
}

// trial runs fn inside an undo group and returns the bytes it changed. It
// keeps the change only when keep is set and fn succeeded; a group the
// caller has open stays as it is.
func (c *Core) trial(fn func() error, keep bool) ([]Edit, error) {
	start := len(c.open)
	dirty := c.dirty
	if !keep {
		// A preview leaves the pending changes as they were.
		c.dirty = [numParts]map[int]struct{}{}
		defer func() { c.dirty = dirty }()
	}
	c.depth++
	err := fn()
	// One Edit per byte, in the order first changed; a byte changed back
	// is left out.
	var edits []Edit
	at := map[[2]int]int{}
	for _, e := range c.open[start:] {
		if e.fn != nil {
			continue
		}
		k := [2]int{int(e.part), int(e.off)}
		if i, ok := at[k]; ok {
			edits[i].New = e.new
			continue
		}
		at[k] = len(edits)
		edits = append(edits, Edit{Part: e.part, Off: int(e.off), Old: e.old, New: e.new})
	}
	kept := edits[:0]
	for _, e := range edits {
		if e.Old != e.New {
			kept = append(kept, e)
		}
	}
	edits = kept
	if err != nil || !keep {
		for i := len(c.open) - 1; i >= start; i-- {
			c.apply(c.open[i], true)
		}
		c.open = c.open[:start]
	}
	c.End()
	if err != nil {
		return nil, err
	}
	return edits, nil
}
