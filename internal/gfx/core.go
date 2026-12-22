package gfx

import (
	"errors"
	"fmt"
	"sort"
)

// Part names one byte array of a model.
type Part uint8

// The parts of the models. Not every model has every part.
const (
	// PartData is the charset, the bitmap or the sprite data.
	PartData Part = iota
	// PartScreen is screen RAM (characters, or bitmap colour nibbles).
	PartScreen
	// PartColour is colour RAM.
	PartColour
	// PartRegs holds VIC-II registers: index 0 is $D020 (border), 1-4 are
	// $D021-$D024 (background colours).
	PartRegs
	// PartMeta holds editor-only attributes; it never appears in Changes.
	PartMeta
	// The parts of a tile/map project (TileMap) that the other models do
	// not have: tile cells (16 bit, little endian), the map (16 bit), the
	// attribute byte of each tile cell, one colour byte per tile, one tag
	// byte per tile and the zero-terminated tile names.
	PartTiles
	PartMap
	PartCellAttr
	PartTileColour
	PartTileTag
	PartTileName
	numParts
)

func (p Part) String() string {
	switch p {
	case PartData:
		return "data"
	case PartScreen:
		return "screen"
	case PartColour:
		return "colour"
	case PartRegs:
		return "regs"
	case PartMeta:
		return "meta"
	case PartTiles:
		return "tiles"
	case PartMap:
		return "map"
	case PartCellAttr:
		return "cellattr"
	case PartTileColour:
		return "tilecolour"
	case PartTileTag:
		return "tiletag"
	case PartTileName:
		return "tilename"
	}
	return fmt.Sprintf("part%d", uint8(p))
}

// Patch is a run of changed bytes: Addr is the offset within the part (the
// asset) and Bytes are the new contents.
type Patch struct {
	Part  Part
	Addr  int
	Bytes []byte
}

// Errors returned by the models.
var (
	ErrRange      = errors.New("gfx: value or position out of range")
	ErrClipType   = errors.New("gfx: clipboard holds a different kind of data")
	ErrNotAllowed = errors.New("gfx: operation not allowed for this format")
)

// ConstraintError is a VIC-II rule that the edit would break.
type ConstraintError struct {
	Msg string // English
	// Key and Arg name the message for translation (key "gfx_rule_*", Arg is
	// {{.Arg1}}); Key is empty for a message that has none.
	Key, Arg string
}

func constraint(key, msg, arg string) *ConstraintError {
	return &ConstraintError{Msg: msg, Key: key, Arg: arg}
}

func (e *ConstraintError) Error() string { return "gfx: " + e.Msg }

// Conflict says why a colour cannot go to a pixel: the cell already needs
// as many colours as it can hold. Cell is in cell units (8x8 pixels in
// hires, 4x8 pixels in multicolour); Colours are the distinct colours the
// cell would need after the edit, Want among them, Limit the most it can
// hold.
type Conflict struct {
	CellX, CellY int
	Colours      []uint8
	Want         uint8
	Limit        int
}

func (c *Conflict) Error() string {
	return fmt.Sprintf("gfx: colour %d does not fit cell (%d,%d): needs %d colours, holds %d",
		c.Want, c.CellX, c.CellY, len(c.Colours), c.Limit)
}

type entry struct {
	off      int32
	part     Part
	old, new byte
	fn       *fnPair
}

// fnPair is a structural step; size is the memory its snapshots hold.
type fnPair struct {
	undo, redo func()
	size       int
}

// entryBytes is the memory counted for one byte poke of the history.
const entryBytes = 16

// Core is the byte store, undo history and change tracking shared by all
// models; models embed it.
type Core struct {
	parts [numParts][]byte
	live  [numParts]bool
	dirty [numParts]map[int]struct{}

	undo, redo [][]entry
	open       []entry
	depth      int
	// undoIDs and redoIDs hold the identity of each step, in step with undo
	// and redo. baseID is the identity of the state below the oldest kept
	// step. See StepID.
	undoIDs, redoIDs []uint64
	baseID, lastID   uint64

	// gens counts the changes of each part; users that cache what they drew
	// compare them (see Gen).
	gens [numParts]uint32
	// histCap, when positive, is the most memory the undo and redo steps may
	// hold; the oldest undo steps are dropped beyond it (see capHistory).
	// histBytes is what they hold, trimmed the number of steps dropped.
	histCap, histBytes, trimmed int
}

// Gen is a counter of the changes made to a part (by edits, undo, redo and
// loading); it only grows.
func (c *Core) Gen(p Part) uint32 { return c.gens[p] }

// Gens is the change counters of all parts, indexed by Part.
type Gens [numParts]uint32

// Gens returns the change counters of all parts.
func (c *Core) Gens() Gens { return c.gens }

func (c *Core) bumpAll() {
	for p := range c.gens {
		c.gens[p]++
	}
}

// capHistory limits the memory of the undo history to n bytes (0 for no
// limit). The step just made is always kept.
func (c *Core) capHistory(n int) { c.histCap = n }

func stepBytes(st []entry) int {
	n := 0
	for _, e := range st {
		if e.fn != nil {
			n += e.fn.size + entryBytes
		} else {
			n += entryBytes
		}
	}
	return n
}

func (c *Core) init(live ...Part) {
	c.capHistory(HistoryCap)
	for _, p := range live {
		c.live[p] = true
	}
}

func (c *Core) peek(p Part, off int) byte { return c.parts[p][off] }

func (c *Core) markDirty(p Part, off int) {
	if !c.live[p] {
		return
	}
	if c.dirty[p] == nil {
		c.dirty[p] = map[int]struct{}{}
	}
	c.dirty[p][off] = struct{}{}
}

func (c *Core) markAll(p Part) {
	for i := range c.parts[p] {
		c.markDirty(p, i)
	}
}

func (c *Core) poke(p Part, off int, v byte) {
	old := c.parts[p][off]
	if old == v {
		return
	}
	c.parts[p][off] = v
	c.gens[p]++
	c.markDirty(p, off)
	c.open = append(c.open, entry{off: int32(off), part: p, old: old, new: v})
	if c.depth == 0 {
		c.commit()
	}
}

// do runs redo now and records the pair for undo/redo (structural edits).
func (c *Core) do(redo, undo func()) {
	c.bumpAll()
	redo()
	c.open = append(c.open, entry{fn: &fnPair{undo: undo, redo: redo}})
	if c.depth == 0 {
		c.commit()
	}
}

func (c *Core) commit() {
	if len(c.open) == 0 {
		return
	}
	if c.histCap > 0 {
		for _, st := range c.redo {
			c.histBytes -= stepBytes(st)
		}
		c.histBytes += stepBytes(c.open)
	}
	c.undo = append(c.undo, c.open)
	c.lastID++
	c.undoIDs = append(c.undoIDs, c.lastID)
	c.redo, c.redoIDs = nil, nil
	c.open = nil
	for c.histCap > 0 && c.histBytes > c.histCap && len(c.undo) > 1 {
		c.histBytes -= stepBytes(c.undo[0])
		c.undo[0] = nil
		c.undo = c.undo[1:]
		c.baseID = c.undoIDs[0]
		c.undoIDs = c.undoIDs[1:]
		c.trimmed++
	}
}

// Begin opens an undo group; everything until the matching End is one step.
// Groups nest.
func (c *Core) Begin() { c.depth++ }

// End closes a group; the outermost End commits the step.
func (c *Core) End() {
	if c.depth == 0 {
		return
	}
	c.depth--
	if c.depth == 0 {
		c.commit()
	}
}

// Abort reverts and drops everything done since the outermost Begin and
// closes the group.
func (c *Core) Abort() {
	for i := len(c.open) - 1; i >= 0; i-- {
		c.apply(c.open[i], true)
	}
	c.open = nil
	c.depth = 0
}

func (c *Core) apply(e entry, undo bool) {
	if e.fn != nil {
		c.bumpAll()
		if undo {
			e.fn.undo()
		} else {
			e.fn.redo()
		}
		return
	}
	v := e.new
	if undo {
		v = e.old
	}
	c.parts[e.part][e.off] = v
	c.gens[e.part]++
	c.markDirty(e.part, int(e.off))
}

// Undo reverts the last step. It reports false if there is none (or a group
// is open).
func (c *Core) Undo() bool {
	if c.depth > 0 || len(c.undo) == 0 {
		return false
	}
	st := c.undo[len(c.undo)-1]
	c.undo = c.undo[:len(c.undo)-1]
	for i := len(st) - 1; i >= 0; i-- {
		c.apply(st[i], true)
	}
	c.redo = append(c.redo, st)
	c.redoIDs = append(c.redoIDs, c.undoIDs[len(c.undoIDs)-1])
	c.undoIDs = c.undoIDs[:len(c.undoIDs)-1]
	return true
}

// Redo repeats the last undone step.
func (c *Core) Redo() bool {
	if c.depth > 0 || len(c.redo) == 0 {
		return false
	}
	st := c.redo[len(c.redo)-1]
	c.redo = c.redo[:len(c.redo)-1]
	for _, e := range st {
		c.apply(e, false)
	}
	c.undo = append(c.undo, st)
	c.undoIDs = append(c.undoIDs, c.redoIDs[len(c.redoIDs)-1])
	c.redoIDs = c.redoIDs[:len(c.redoIDs)-1]
	return true
}

// UndoDepth is the position in the history: the number of steps made and not
// undone, counting the oldest ones dropped by the memory cap. It tells
// whether anything changed since a position was noted. UndoSteps is the
// number of steps that can be undone.
func (c *Core) UndoDepth() int { return c.trimmed + len(c.undo) }

// StepID names the state of the data: the identity of the newest step that is
// not undone (a base value when there is none). Undo and Redo walk back and
// forth over the same identities, while a new edit after an Undo gets a new
// one, so a note of StepID tells "the same state as then" even when the
// history was cut and grew again to the same depth (UndoDepth does not).
func (c *Core) StepID() uint64 {
	if n := len(c.undoIDs); n > 0 {
		return c.undoIDs[n-1]
	}
	return c.baseID
}

// UndoSteps is the number of steps available to Undo.
func (c *Core) UndoSteps() int { return len(c.undo) }

// RedoDepth is the number of undone steps that can be redone.
func (c *Core) RedoDepth() int { return len(c.redo) }

// ClearHistory forgets all undo and redo steps.
func (c *Core) ClearHistory() {
	c.baseID = c.StepID() // the data keeps its identity: a saved note stays true
	c.undo, c.redo, c.open, c.depth = nil, nil, nil, 0
	c.undoIDs, c.redoIDs = nil, nil
	c.histBytes, c.trimmed = 0, 0
}

// HistoryTrimmed is the number of undo steps dropped by the memory cap since
// the history was last cleared.
func (c *Core) HistoryTrimmed() int { return c.trimmed }

// HistoryBytes is the memory held by the undo and redo steps (only counted
// when a cap is set).
func (c *Core) HistoryBytes() int { return c.histBytes }

// Bytes returns a copy of a part.
func (c *Core) Bytes(p Part) []byte {
	if p >= numParts {
		return nil
	}
	return append([]byte(nil), c.parts[p]...)
}

// Changes returns the bytes changed since the last ClearChanges, as sorted
// runs per live part, with the current contents. Editor-only (meta) parts
// are left out.
func (c *Core) Changes() []Patch {
	var out []Patch
	for p := Part(0); p < numParts; p++ {
		if len(c.dirty[p]) == 0 {
			continue
		}
		offs := make([]int, 0, len(c.dirty[p]))
		for o := range c.dirty[p] {
			if o < len(c.parts[p]) {
				offs = append(offs, o)
			}
		}
		sort.Ints(offs)
		for i := 0; i < len(offs); {
			j := i + 1
			for j < len(offs) && offs[j] == offs[j-1]+1 {
				j++
			}
			out = append(out, Patch{Part: p, Addr: offs[i],
				Bytes: append([]byte(nil), c.parts[p][offs[i]:offs[j-1]+1]...)})
			i = j
		}
	}
	return out
}

// ClearChanges forgets the pending changes.
func (c *Core) ClearChanges() { c.dirty = [numParts]map[int]struct{}{} }

// TakeChanges is Changes followed by ClearChanges.
func (c *Core) TakeChanges() []Patch {
	p := c.Changes()
	c.ClearChanges()
	return p
}

// replace sets a whole part from a file (not undoable; history is cleared).
func (c *Core) replace(p Part, b []byte) error {
	if len(b) != len(c.parts[p]) {
		return fmt.Errorf("gfx: %v needs %d bytes, got %d", p, len(c.parts[p]), len(b))
	}
	copy(c.parts[p], b)
	c.markAll(p)
	c.ClearHistory()
	return nil
}
