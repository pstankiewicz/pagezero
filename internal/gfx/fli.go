package gfx

import "sort"

// FLIMode is one of the FLI display modes.
type FLIMode uint8

// The FLI family. All of them change the screen RAM (the colours) on every
// raster line instead of every eighth, by writing $D011 and $D018 on each
// line. NUFLI, which adds sprites, has a model of its own (see NUFLI).
const (
	// AFLI is the hires variant: 320x200, two colours per 8x1 pixels, the
	// colour pair read from the screen RAM of the line (8 screens).
	AFLI FLIMode = iota
	// FLIMulti is the multicolour variant: 160x200, per 4x1 pixels the
	// background plus two colours of the line's screen RAM, plus the colour
	// RAM colour, which is the same for the 8 lines of a cell.
	FLIMulti
	// IFLI is two multicolour FLI frames shown alternately on every
	// frame (50 Hz); the eye mixes them. One colour RAM serves both. The
	// second frame is shown one hires pixel to the right ($D016 = $19), so
	// the mixed picture has a finer horizontal resolution.
	IFLI
)

// Sizes of the FLI data.
const (
	FLIScreens   = 8    // screen RAMs, one per raster line of a cell
	FLIBugCols   = 3    // cells at the left edge the FLI bug spoils
	FLIBugColour = 15   // colour of the bug cells of a hires (AFLI) picture
	fliMaxLines  = 200  // raster lines
	fliFrameData = 8000 // bitmap bytes of a frame
	fliFrameScr  = FLIScreens * 1000
)

func (m FLIMode) String() string {
	switch m {
	case AFLI:
		return "afli"
	case FLIMulti:
		return "fli"
	}
	return "ifli"
}

// Multi reports whether the mode uses multicolour pixels.
func (m FLIMode) Multi() bool { return m != AFLI }

// Frames is the number of pictures shown alternately.
func (m FLIMode) Frames() int {
	if m == IFLI {
		return 2
	}
	return 1
}

// FLI is an FLI, AFLI or IFLI picture. It is a Canvas on the frame selected
// with SetFrame; values are C64 colours 0-15.
//
// Parts: PartData holds the bitmap of each frame (8000 bytes), PartScreen the
// screens (8 x 1000 bytes per frame; screen s holds the colours of raster
// line y with y%8 == s), PartColour the colour RAM (1000 bytes, shared by
// both frames of IFLI; none for AFLI), PartRegs border and $D021 and, in a
// picture with a background per line (FLI Graph, Gunpaint), PartMeta the
// background of each of the 200 lines (shared by both frames).
//
// The first three cells of every line are the FLI bug: the editor does not
// let you draw there (see BugCell). What they show does not depend on the
// bitmap there: colour 15 in AFLI and the line's background in the
// multicolour modes (the displayer clears their bitmap bytes).
type FLI struct {
	Core
	mode  FLIMode
	frame int
	// tied is the first line from which all lines share one background (a
	// file format may store fewer than 200); 200 when none are tied.
	tied int

	// Origin is opaque data a file reader keeps so that its writer can
	// restore what the model cannot express.
	Origin any
}

// NewFLI returns an empty picture of the mode, every pixel colour 0, with
// one background for all lines.
func NewFLI(mode FLIMode) *FLI {
	f := &FLI{mode: mode, tied: fliMaxLines}
	f.init(PartData, PartScreen, PartColour, PartRegs)
	n := mode.Frames()
	f.parts[PartData] = make([]byte, n*fliFrameData)
	f.parts[PartScreen] = make([]byte, n*fliFrameScr)
	if mode.Multi() {
		f.parts[PartColour] = make([]byte, Cells)
	}
	f.parts[PartRegs] = make([]byte, 5)
	return f
}

// NewFLILineBg returns an empty multicolour picture whose every line has a
// background of its own (as FLI Graph and Gunpaint keep them). For AFLI it
// is NewFLI.
func NewFLILineBg(mode FLIMode) *FLI {
	f := NewFLI(mode)
	if mode.Multi() {
		f.parts[PartMeta] = make([]byte, fliMaxLines)
	}
	return f
}

// FLIData is a picture as a file holds it. Bitmap and Screens hold every
// frame one after the other; Colour is ignored for AFLI.
type FLIData struct {
	Bitmap, Screens, Colour []byte
	// LineBg is the background of each of the 200 lines, or nil when the
	// picture has one background (Background) for all lines. Multicolour
	// modes only.
	LineBg []byte
	// TiedFrom is the first line from which the file keeps one background
	// for all remaining lines (0: none).
	TiedFrom           int
	Border, Background byte
}

// NewFLIFrom builds a picture from file parts, bytes kept as given.
func NewFLIFrom(mode FLIMode, d FLIData) (*FLI, error) {
	f := NewFLI(mode)
	if err := f.replace(PartData, d.Bitmap); err != nil {
		return nil, err
	}
	if err := f.replace(PartScreen, d.Screens); err != nil {
		return nil, err
	}
	if mode.Multi() {
		if err := f.replace(PartColour, d.Colour); err != nil {
			return nil, err
		}
	}
	if d.LineBg != nil {
		if !mode.Multi() || len(d.LineBg) != fliMaxLines || d.TiedFrom < 0 || d.TiedFrom >= fliMaxLines {
			return nil, ErrRange
		}
		f.parts[PartMeta] = append([]byte(nil), d.LineBg...)
		if d.TiedFrom > 0 {
			f.tied = d.TiedFrom
		}
	}
	f.parts[PartRegs][0], f.parts[PartRegs][1] = d.Border, d.Background
	f.markAll(PartRegs)
	f.ClearChanges()
	return f, nil
}

// Mode returns the display mode.
func (f *FLI) Mode() FLIMode { return f.mode }

// Frames is the number of pictures.
func (f *FLI) Frames() int { return f.mode.Frames() }

// Frame is the picture the canvas shows and edits.
func (f *FLI) Frame() int { return f.frame }

// SetFrame selects the picture to edit; it is not an undo step.
func (f *FLI) SetFrame(i int) {
	if i >= 0 && i < f.Frames() {
		f.frame = i
	}
}

// Border returns the border colour.
func (f *FLI) Border() uint8 { return f.parts[PartRegs][0] & 15 }

// SetBorder sets the border colour.
func (f *FLI) SetBorder(c uint8) error {
	if c > 15 {
		return ErrRange
	}
	f.poke(PartRegs, 0, c)
	return nil
}

// Background returns the global background ($D021, multicolour modes).
func (f *FLI) Background() uint8 { return f.parts[PartRegs][1] & 15 }

// SetBackground sets the background of every line.
func (f *FLI) SetBackground(c uint8) error {
	if c > 15 {
		return ErrRange
	}
	f.Begin()
	f.poke(PartRegs, 1, c)
	for i := range f.parts[PartMeta] {
		f.poke(PartMeta, i, c)
	}
	f.End()
	return nil
}

// HasLineBackgrounds reports whether every line has a background colour of
// its own.
func (f *FLI) HasLineBackgrounds() bool { return f.parts[PartMeta] != nil }

// LineBackground is the background colour of raster line y (0-199).
func (f *FLI) LineBackground(y int) uint8 {
	if f.parts[PartMeta] != nil && y >= 0 && y < fliMaxLines {
		return f.parts[PartMeta][y] & 15
	}
	return f.Background()
}

// SetLineBackground sets the background of lines y0..y1. Lines a file format
// keeps together (see FLIData.TiedFrom) change together.
func (f *FLI) SetLineBackground(y0, y1 int, c uint8) error {
	if f.parts[PartMeta] == nil {
		return ErrNotAllowed
	}
	if c > 15 || y0 < 0 || y1 >= fliMaxLines || y0 > y1 {
		return ErrRange
	}
	if y1 >= f.tied {
		y0, y1 = min(y0, f.tied), fliMaxLines-1
	}
	f.Begin()
	for y := y0; y <= y1; y++ {
		f.poke(PartMeta, y, c)
	}
	f.End()
	return nil
}

// ColourRAM returns the colour RAM colour of a cell (multicolour modes).
func (f *FLI) ColourRAM(cell int) uint8 {
	if !f.mode.Multi() || cell < 0 || cell >= Cells {
		return 0
	}
	return f.parts[PartColour][cell] & 15
}

// ScreenByte is the screen RAM byte of raster line y of a cell in a frame:
// the high nibble is the colour of the "1" bits (AFLI) or "01" pairs, the
// low nibble that of the "0" bits or "10" pairs.
// Lines 197-199 show the screen byte of line 196 (see FLILastBadLine).
func (f *FLI) ScreenByte(frame, y, cell int) byte {
	return f.parts[PartScreen][f.scrOff(frame, y, cell)]
}

// FLILastBadLine is the last picture line the VIC-II can make a bad line:
// it makes them only up to raster line $F7 (247 = 51 + 196). Lines 197-199
// keep the screen colours read on line 196, so in every cell lines 196-199
// share one screen byte (the bitmap still has a line of its own for each).
const FLILastBadLine = 196

// screenLine is the picture line whose screen RAM read line y shows.
func screenLine(y int) int { return min(y, FLILastBadLine) }

func (f *FLI) scrOff(frame, y, cell int) int {
	return (frame*FLIScreens+screenLine(y)%8)*1000 + cell
}

// Kind names the data type for the clipboard.
func (f *FLI) Kind() string { return "fli-" + f.mode.String() }

// Size is the canvas size in logical pixels.
func (f *FLI) Size() (int, int) { return 40 * f.cw(), fliMaxLines }

// PixelW is the width of a logical pixel in hires pixels.
func (f *FLI) PixelW() int {
	if f.mode.Multi() {
		return 2
	}
	return 1
}

func (f *FLI) cw() int {
	if f.mode.Multi() {
		return 4
	}
	return 8
}

// BugCell reports whether the cell at the given column is spoilt by the FLI
// bug: the first three cells of every line (the video matrix is not read
// there because the bad line starts late). The bitmap bytes there are kept
// but never shown.
func BugCell(col int) bool { return col >= 0 && col < FLIBugCols }

func (f *FLI) dataOff(frame, cell, y int) int { return frame*fliFrameData + cell*8 + y%8 }

func (f *FLI) raw(frame, cell, y, px int) int {
	by := f.parts[PartData][f.dataOff(frame, cell, y)]
	if f.mode.Multi() {
		return int(by>>(6-2*px)) & 3
	}
	return int(by>>(7-px)) & 1
}

// slots are the colours of the pixel values of a line of a cell.
func (f *FLI) slots(frame, y, cell int) (s [4]uint8) {
	sc := f.ScreenByte(frame, y, cell)
	if f.mode.Multi() {
		s[0], s[1], s[2], s[3] = f.LineBackground(y), sc>>4, sc&15, f.ColourRAM(cell)
	} else {
		s[0], s[1] = sc&15, sc>>4
	}
	return
}

// colourOf is the colour at logical pixel (x, y) of a frame.
func (f *FLI) colourOf(frame, x, y int) int { return f.viewColour(frame, x, y, ViewMachine) }

func (f *FLI) viewColour(frame, x, y int, view FLIView) int {
	cw := f.cw()
	if BugCell(x / cw) {
		if f.mode.Multi() {
			return int(f.LineBackground(y))
		}
		return FLIBugColour
	}
	cell := (y/8)*40 + x/cw
	s := f.slots(frame, y, cell)
	if view == ViewEditor && y > FLILastBadLine {
		sc := f.parts[PartScreen][(frame*FLIScreens+y%8)*1000+cell]
		if f.mode.Multi() {
			s[1], s[2] = sc>>4, sc&15
		} else {
			s[0], s[1] = sc&15, sc>>4
		}
	}
	return int(s[f.raw(frame, cell, y, x%cw)])
}

// At returns the colour at (x, y) of the current frame, or -1 outside. In
// the second frame of IFLI this is the picture as drawn, before the shift
// by one pixel that Render applies.
func (f *FLI) At(x, y int) int {
	if !inGrid(f, x, y) {
		return -1
	}
	return f.colourOf(f.frame, x, y)
}

// FLIView selects how a picture is rendered.
type FLIView uint8

const (
	// ViewMachine is what the VIC-II shows and what PageZero's displayer
	// shows: lines 197-199 keep the screen colours of line 196.
	ViewMachine FLIView = iota
	// ViewEditor is what the FLI editors' own previews (and RECOIL) show:
	// lines 197-199 take their colours from screens 5-7, as the file
	// stores them, though no C64 displays them so.
	ViewEditor
)

// Render returns the colour of every hires pixel (320x200) of a frame as the
// machine shows it: the second frame of IFLI is one pixel to the right, with
// the line's background in the first pixel.
func (f *FLI) Render(frame int) []uint8 { return f.RenderView(frame, ViewMachine) }

// RenderView is Render in the given view.
func (f *FLI) RenderView(frame int, view FLIView) []uint8 {
	out := make([]uint8, 320*fliMaxLines)
	if frame < 0 || frame >= f.Frames() {
		return out
	}
	shift := 0
	if f.mode == IFLI && frame == 1 {
		shift = 1
	}
	pw := f.PixelW()
	for y := 0; y < fliMaxLines; y++ {
		row := out[y*320 : (y+1)*320]
		for x := 0; x < shift; x++ {
			row[x] = f.LineBackground(y)
		}
		for x := shift; x < 320; x++ {
			row[x] = uint8(f.viewColour(frame, (x-shift)/pw, y, view))
		}
	}
	return out
}

// lineWant is the colours of the pixels of one line of a cell.
type lineWant [8]uint8

// cellWant is what a cell of a frame must show, line by line.
type cellWant [8]lineWant

func (f *FLI) wantOf(frame, cell int) cellWant {
	var w cellWant
	cw := f.cw()
	cy := cell / 40
	for l := 0; l < 8; l++ {
		s := f.slots(frame, cy*8+l, cell)
		for px := 0; px < cw; px++ {
			w[l][px] = s[f.raw(frame, cell, cy*8+l, px)]
		}
	}
	return w
}

// lineGroups are the lines (0-7) of a cell of cell row cy, grouped by the
// screen byte they share: one line each, except lines 196-199, which all
// show the screen of line 196.
func lineGroups(cy int) [][]int {
	var out [][]int
	for l := 0; l < 8; l++ {
		y := cy*8 + l
		if n := len(out); n > 0 && screenLine(y) == screenLine(y-1) {
			out[n-1] = append(out[n-1], l)
			continue
		}
		out = append(out, []int{l})
	}
	return out
}

// fliLine is the encoding of one raster line of a cell.
type fliLine struct {
	hi, lo uint8
	bits   uint8 // AFLI: the 8 pixels; multicolour: four 2-bit pairs
}

type fliPlan struct {
	c3    uint8
	lines [8]fliLine
	ok    [8]bool // the line could be encoded
}

// pickSlots chooses the two screen colours for the colours a group of lines
// needs (at most two), keeping the current ones where it can.
func pickSlots(need []uint8, hi, lo uint8) (uint8, uint8) {
	keepHi, keepLo := false, false
	for _, c := range need {
		if c == hi {
			keepHi = true
		} else if c == lo {
			keepLo = true
		}
	}
	for _, c := range need {
		if c == hi || c == lo {
			continue
		}
		if !keepHi {
			hi, keepHi = c, true
		} else if !keepLo {
			lo, keepLo = c, true
		}
	}
	return hi, lo
}

// planCell encodes the 8 lines of a cell; c3 is the colour RAM colour of a
// multicolour cell. A group of lines that needs more colours than the
// screen byte holds is not encoded (ok false for its lines) and its colours
// are returned.
func (f *FLI) planCell(frame, cell int, want cellWant, c3 uint8) (p fliPlan, bad []Conflict) {
	cy := cell / 40
	cw := f.cw()
	p.c3 = c3
	for _, g := range lineGroups(cy) {
		cur := f.slots(frame, cy*8+g[0], cell)
		var hi, lo uint8
		if f.mode.Multi() {
			hi, lo = cur[1], cur[2]
		} else {
			hi, lo = cur[1], cur[0]
		}
		var need []uint8
		var seen [16]bool
		for _, l := range g {
			bg := f.LineBackground(cy*8 + l)
			for px := 0; px < cw; px++ {
				c := want[l][px]
				if seen[c] || (f.mode.Multi() && (c == bg || c == c3)) {
					continue
				}
				seen[c] = true
				need = append(need, c)
			}
		}
		if len(need) > 2 {
			lim := 2
			if f.mode.Multi() {
				lim = 3
			}
			bad = append(bad, Conflict{CellX: cell % 40, CellY: cy*8 + g[0], Colours: need, Limit: lim})
			continue
		}
		hi, lo = pickSlots(need, hi, lo)
		for _, l := range g {
			y := cy*8 + l
			var bits uint8
			if f.mode.Multi() {
				ns := [4]uint8{f.LineBackground(y), hi, lo, c3}
				for px := 0; px < 4; px++ {
					c := want[l][px]
					r := uint8(f.raw(frame, cell, y, px))
					var v uint8
					switch {
					case ns[r] == c: // a pixel keeps its value when it still fits
						v = r
					case c == ns[0]:
						v = 0
					case c == c3:
						v = 3
					case c == hi:
						v = 1
					default:
						v = 2
					}
					bits |= v << (6 - 2*px)
				}
			} else {
				ns := [2]uint8{lo, hi}
				for px := 0; px < 8; px++ {
					r := f.raw(frame, cell, y, px)
					if ns[r] == want[l][px] {
						bits |= uint8(r) << (7 - px)
					} else if want[l][px] == hi {
						bits |= 1 << (7 - px)
					}
				}
			}
			p.lines[l] = fliLine{hi: hi, lo: lo, bits: bits}
			p.ok[l] = true
		}
	}
	return p, bad
}

// c3Candidates are the colour RAM colours to try for a cell: the current
// one, then the colours of the cell, the most used first.
func (f *FLI) c3Candidates(frame, cell int, want cellWant) []uint8 {
	var count [16]int
	cy := cell / 40
	for l := 0; l < 8; l++ {
		bg := f.LineBackground(cy*8 + l)
		var in [16]bool
		for px := 0; px < 4; px++ {
			if c := want[l][px]; c != bg {
				in[c] = true
			}
		}
		for c, ok := range in {
			if ok {
				count[c]++
			}
		}
	}
	cur := f.ColourRAM(cell)
	out := []uint8{cur}
	var rest []uint8
	for c := 0; c < 16; c++ {
		if count[c] > 0 && uint8(c) != cur {
			rest = append(rest, uint8(c))
		}
	}
	sort.SliceStable(rest, func(a, b int) bool { return count[rest[a]] > count[rest[b]] })
	return append(out, rest...)
}

// resolve finds the plans of a cell: one for the frame (given what it must
// show) and, in IFLI when the shared colour RAM colour changes, one for the
// other frame so that its picture stays as it is.
func (f *FLI) resolve(frame, cell int, want cellWant) (plans [2]*fliPlan, err error) {
	if !f.mode.Multi() {
		p, bad := f.planCell(frame, cell, want, 0)
		if len(bad) > 0 {
			return plans, &bad[0]
		}
		plans[frame] = &p
		return plans, nil
	}
	other := 1 - frame
	var otherWant cellWant
	two := f.Frames() == 2
	if two {
		otherWant = f.wantOf(other, cell)
	}
	cur := f.ColourRAM(cell)
	for _, c3 := range f.c3Candidates(frame, cell, want) {
		p, bad := f.planCell(frame, cell, want, c3)
		if len(bad) > 0 {
			continue
		}
		plans[frame] = &p
		if two {
			q, bad := f.planCell(other, cell, otherWant, c3)
			if len(bad) > 0 {
				continue
			}
			if c3 != cur || f.planDiffers(other, cell, q) {
				plans[other] = &q
			}
		}
		return plans, nil
	}
	var cols []uint8
	var seen [16]bool
	for l := 0; l < 8; l++ {
		for px := 0; px < 4; px++ {
			if c := want[l][px]; !seen[c] {
				seen[c] = true
				cols = append(cols, c)
			}
		}
	}
	return plans, &Conflict{CellX: cell % 40, CellY: cell / 40, Colours: cols, Limit: 3}
}

func (f *FLI) planDiffers(frame, cell int, p fliPlan) bool {
	cy := cell / 40
	for l := 0; l < 8; l++ {
		y := cy*8 + l
		if f.parts[PartData][f.dataOff(frame, cell, y)] != p.lines[l].bits ||
			f.ScreenByte(frame, y, cell) != p.lines[l].hi<<4|p.lines[l].lo {
			return true
		}
	}
	return false
}

// writePlan stores the encoded lines of a cell, touching only bytes that
// change.
func (f *FLI) writePlan(frame, cell int, p fliPlan) {
	cy := cell / 40
	if f.mode.Multi() {
		if old := f.parts[PartColour][cell]; old&15 != p.c3 {
			f.poke(PartColour, cell, old&0xF0|p.c3)
		}
	}
	for l := 0; l < 8; l++ {
		if !p.ok[l] {
			continue
		}
		y := cy*8 + l
		f.poke(PartScreen, f.scrOff(frame, y, cell), p.lines[l].hi<<4|p.lines[l].lo)
		f.poke(PartData, f.dataOff(frame, cell, y), p.lines[l].bits)
	}
}

// Check says whether Set(x, y, v) would work.
func (f *FLI) Check(x, y, v int) error {
	if !inGrid(f, x, y) || v < 0 || v > 15 {
		return ErrRange
	}
	cw := f.cw()
	if BugCell(x / cw) {
		if f.At(x, y) == v {
			return nil
		}
		return constraint("gfx_rule_fli_bug", "the first three columns are spoilt by the FLI bug", "")
	}
	cell := (y/8)*40 + x/cw
	w := f.wantOf(f.frame, cell)
	w[y%8][x%cw] = uint8(v)
	_, err := f.resolve(f.frame, cell, w)
	return withWant(err, v)
}

// Set changes one pixel of the current frame.
func (f *FLI) Set(x, y, v int) error {
	if err := f.Check(x, y, v); err != nil {
		return err
	}
	if f.At(x, y) == v {
		return nil
	}
	cw := f.cw()
	cell := (y/8)*40 + x/cw
	w := f.wantOf(f.frame, cell)
	w[y%8][x%cw] = uint8(v)
	plans, err := f.resolve(f.frame, cell, w)
	if err != nil {
		return withWant(err, v)
	}
	f.Begin()
	for fr, p := range plans {
		if p != nil {
			f.writePlan(fr, cell, *p)
		}
	}
	f.End()
	return nil
}

// Paint sets pixel (x, y) of the current frame to colour v as one undo step,
// changing the cell's colour slots as needed, and returns the bytes it
// changed (see Painter).
func (f *FLI) Paint(x, y, v int) ([]Edit, error) {
	return f.trial(func() error { return f.Set(x, y, v) }, true)
}

// PaintPreview returns what Paint would change, changing nothing.
func (f *FLI) PaintPreview(x, y, v int) ([]Edit, error) {
	return f.trial(func() error { return f.Set(x, y, v) }, false)
}

// Write replaces the w*h colours at (x, y) of the current frame, all or
// nothing. Pixels in the FLI bug cells are left as they are.
func (f *FLI) Write(x, y, w, h int, vals []int) error {
	cvw, cvh := f.Size()
	if w < 0 || h < 0 || len(vals) != w*h || x < 0 || y < 0 || x+w > cvw || y+h > cvh {
		return ErrRange
	}
	for _, v := range vals {
		if v < 0 || v > 15 {
			return ErrRange
		}
	}
	cw := f.cw()
	cells := map[int]*cellWant{}
	var order []int
	for i, v := range vals {
		px, py := x+i%w, y+i/w
		if BugCell(px / cw) {
			continue
		}
		cell := (py/8)*40 + px/cw
		cwnt, ok := cells[cell]
		if !ok {
			t := f.wantOf(f.frame, cell)
			cwnt = &t
			cells[cell] = cwnt
			order = append(order, cell)
		}
		cwnt[py%8][px%cw] = uint8(v)
	}
	jobs := make([][2]*fliPlan, len(order))
	for i, cell := range order {
		plans, err := f.resolve(f.frame, cell, *cells[cell])
		if err != nil {
			return conflictWant(err)
		}
		jobs[i] = plans
	}
	f.Begin()
	for i, plans := range jobs {
		for fr, p := range plans {
			if p != nil {
				f.writePlan(fr, order[i], *p)
			}
		}
	}
	f.End()
	return nil
}

func conflictWant(err error) error {
	if c, ok := err.(*Conflict); ok && len(c.Colours) > 0 {
		c.Want = c.Colours[len(c.Colours)-1]
	}
	return err
}

// FLIFromColours builds a picture from images of colour indexes, one per
// frame (320x200 hires or 160x200 multicolour each), with one background
// bg for all lines (multicolour modes). Cells (in AFLI lines) that need more
// colours than the mode can hold, and bug cells, are left empty and the
// conflicts returned; the editor marks them red.
func FLIFromColours(mode FLIMode, imgs [][]uint8, bg uint8) (*FLI, []Conflict, error) {
	f := NewFLI(mode)
	w, h := f.Size()
	if len(imgs) != mode.Frames() || bg > 15 {
		return nil, nil, ErrRange
	}
	for _, img := range imgs {
		if len(img) != w*h {
			return nil, nil, ErrRange
		}
		for _, c := range img {
			if c > 15 {
				return nil, nil, ErrRange
			}
		}
	}
	if mode.Multi() {
		f.parts[PartRegs][1] = bg
	}
	cw := f.cw()
	var bad []Conflict
	for fr := range imgs {
		f.frame = fr
		for cell := 0; cell < Cells; cell++ {
			cx, cy := cell%40, cell/40
			if BugCell(cx) {
				continue
			}
			var want cellWant
			for l := 0; l < 8; l++ {
				for px := 0; px < cw; px++ {
					want[l][px] = imgs[fr][(cy*8+l)*w+cx*cw+px]
				}
			}
			if mode == AFLI {
				p, conflicts := f.planCell(fr, cell, want, 0)
				bad = append(bad, conflicts...)
				f.writePlan(fr, cell, p)
				continue
			}
			plans, err := f.resolve(fr, cell, want)
			if err != nil {
				bad = append(bad, *err.(*Conflict))
				continue
			}
			for k, p := range plans {
				if p != nil {
					f.writePlan(k, cell, *p)
				}
			}
		}
	}
	f.frame = 0
	f.ClearHistory()
	f.ClearChanges()
	return f, bad, nil
}
