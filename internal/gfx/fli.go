package gfx

import "sort"

// FLIMode is one of the four FLI display modes.
type FLIMode uint8

// The FLI family. All of them change the screen RAM (the colours) on every
// raster line instead of every eighth, by writing $D011 and $D018 on each
// line.
const (
	// AFLI is the hires variant: 320x200, two colours per 8x1 pixels, the
	// colour pair read from the screen RAM of the line (8 screens).
	AFLI FLIMode = iota
	// FLIMulti is the multicolour variant: 160x200, per 4x1 pixels the
	// background plus two colours of the line's screen RAM, plus the colour
	// RAM colour, which is the same for the 8 lines of a cell.
	FLIMulti
	// IFLI is two multicolour FLI frames shown alternately on every
	// frame (50 Hz); the eye mixes them. One colour RAM serves both.
	IFLI
	// NUFLI is IFLI with a background colour ($D021) of its own on every
	// raster line of both frames.
	NUFLI
)

// Sizes of the FLI data.
const (
	FLIScreens   = 8    // screen RAMs, one per raster line of a cell
	FLIBugCols   = 3    // cells at the left edge the FLI bug spoils
	FLIBugColour = 15   // colour the bug cells show in a hires bit pair or MC "1" pixel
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
	case IFLI:
		return "ifli"
	}
	return "nufli"
}

// Multi reports whether the mode uses multicolour pixels.
func (m FLIMode) Multi() bool { return m != AFLI }

// Frames is the number of pictures shown alternately.
func (m FLIMode) Frames() int {
	if m == IFLI || m == NUFLI {
		return 2
	}
	return 1
}

// FLI is an FLI, AFLI, IFLI or NUFLI picture. It is a Canvas on the frame
// selected with SetFrame; values are C64 colours 0-15.
//
// Parts: PartData holds the bitmap of each frame (8000 bytes), PartScreen the
// screens (8 x 1000 bytes per frame; screen s holds the colours of raster
// line y with y%8 == s), PartColour the colour RAM (1000 bytes, shared by
// both frames of IFLI; none for AFLI), PartRegs border and $D021 and
// PartMeta the NUFLI background of every line (200 bytes per frame).
//
// The first three cells of every line are the FLI bug: the editor does not
// let you draw there (see BugCell).
type FLI struct {
	Core
	mode  FLIMode
	frame int

	// Origin is opaque data a file reader keeps so that its writer can
	// restore what the model cannot express.
	Origin any
}

// NewFLI returns an empty picture of the mode: every pixel colour 0.
func NewFLI(mode FLIMode) *FLI {
	f := &FLI{mode: mode}
	f.init(PartData, PartScreen, PartColour, PartRegs)
	n := mode.Frames()
	f.parts[PartData] = make([]byte, n*fliFrameData)
	f.parts[PartScreen] = make([]byte, n*fliFrameScr)
	if mode.Multi() {
		f.parts[PartColour] = make([]byte, Cells)
	}
	f.parts[PartRegs] = make([]byte, 5)
	if mode == NUFLI {
		f.parts[PartMeta] = make([]byte, n*fliMaxLines)
	}
	return f
}

// NewFLIFrom builds a picture from file parts, bytes kept as given. colour
// is ignored for AFLI; bitmap and screens hold every frame one after the
// other.
func NewFLIFrom(mode FLIMode, bitmap, screens, colour, lineBg []byte, border, bg byte) (*FLI, error) {
	f := NewFLI(mode)
	if err := f.replace(PartData, bitmap); err != nil {
		return nil, err
	}
	if err := f.replace(PartScreen, screens); err != nil {
		return nil, err
	}
	if mode.Multi() {
		if err := f.replace(PartColour, colour); err != nil {
			return nil, err
		}
	}
	if mode == NUFLI {
		if len(lineBg) != len(f.parts[PartMeta]) {
			return nil, ErrRange
		}
		copy(f.parts[PartMeta], lineBg)
	}
	f.parts[PartRegs][0], f.parts[PartRegs][1] = border, bg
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

// SetBackground sets the background of every line. In NUFLI it also resets
// the background of each line of both frames.
func (f *FLI) SetBackground(c uint8) error {
	if c > 15 {
		return ErrRange
	}
	f.Begin()
	f.poke(PartRegs, 1, c)
	if f.mode == NUFLI {
		for i := range f.parts[PartMeta] {
			f.poke(PartMeta, i, c)
		}
	}
	f.End()
	return nil
}

// LineBackground is the background colour of raster line y in a frame
// (the same for all lines except in NUFLI).
func (f *FLI) LineBackground(frame, y int) uint8 {
	if f.mode == NUFLI && frame >= 0 && frame < 2 && y >= 0 && y < fliMaxLines {
		return f.parts[PartMeta][frame*fliMaxLines+y] & 15
	}
	return f.Background()
}

// SetLineBackground sets the NUFLI background of lines y0..y1 of a frame.
func (f *FLI) SetLineBackground(frame, y0, y1 int, c uint8) error {
	if f.mode != NUFLI {
		return ErrNotAllowed
	}
	if c > 15 || frame < 0 || frame > 1 || y0 < 0 || y1 >= fliMaxLines || y0 > y1 {
		return ErrRange
	}
	f.Begin()
	for y := y0; y <= y1; y++ {
		f.poke(PartMeta, frame*fliMaxLines+y, c)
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
func (f *FLI) ScreenByte(frame, y, cell int) byte {
	return f.parts[PartScreen][(frame*FLIScreens+y%8)*1000+cell]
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
// but never shown as drawn.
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
		s[0], s[1], s[2], s[3] = f.LineBackground(frame, y), sc>>4, sc&15, f.ColourRAM(cell)
	} else {
		s[0], s[1] = sc&15, sc>>4
	}
	return
}

// colourOf is the colour shown at logical pixel (x, y) of a frame.
func (f *FLI) colourOf(frame, x, y int) int {
	cw := f.cw()
	cell := (y/8)*40 + x/cw
	r := f.raw(frame, cell, y, x%cw)
	if BugCell(x / cw) {
		if f.mode.Multi() && r == 0 {
			return int(f.LineBackground(frame, y))
		}
		return FLIBugColour
	}
	return int(f.slots(frame, y, cell)[r])
}

// At returns the colour at (x, y) of the current frame, or -1 outside.
func (f *FLI) At(x, y int) int {
	if !inGrid(f, x, y) {
		return -1
	}
	return f.colourOf(f.frame, x, y)
}

// Render returns the colour of every hires pixel (320x200) of a frame.
func (f *FLI) Render(frame int) []uint8 {
	out := make([]uint8, 320*fliMaxLines)
	if frame < 0 || frame >= f.Frames() {
		return out
	}
	w, _ := f.Size()
	pw := f.PixelW()
	for y := 0; y < fliMaxLines; y++ {
		for x := 0; x < w; x++ {
			c := uint8(f.colourOf(frame, x, y))
			for k := 0; k < pw; k++ {
				out[y*320+x*pw+k] = c
			}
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

// fliLine is the encoding of one raster line of a cell.
type fliLine struct {
	hi, lo uint8
	bits   uint8 // AFLI: the 8 pixels; multicolour: four 2-bit pairs
}

type fliPlan struct {
	c3    uint8
	lines [8]fliLine
}

// planAFLI encodes one hires line of a cell. Each of the two colours of the
// line sits in the screen byte; existing slot colours are reused.
func (f *FLI) planAFLI(frame, y, cell int, want lineWant) (fliLine, error) {
	cur := f.slots(frame, y, cell) // [0] lo (0 bits), [1] hi (1 bits)
	var cols []uint8
	var seen [16]bool
	for i := 0; i < 8; i++ {
		if !seen[want[i]] {
			seen[want[i]] = true
			cols = append(cols, want[i])
		}
	}
	if len(cols) > 2 {
		return fliLine{}, &Conflict{CellX: cell % 40, CellY: y, Colours: cols, Limit: 2}
	}
	hi, lo := cur[1], cur[0]
	switch len(cols) {
	case 1:
		c := cols[0]
		if c != hi && c != lo {
			lo = c
		}
	case 2:
		a, b := cols[0], cols[1]
		switch {
		case (a == hi && b == lo) || (b == hi && a == lo):
		case a == hi || b == hi:
			if a == hi {
				lo = b
			} else {
				lo = a
			}
		case a == lo || b == lo:
			if a == lo {
				hi = b
			} else {
				hi = a
			}
		default:
			hi, lo = a, b
		}
	}
	var bits uint8
	for i := 0; i < 8; i++ {
		// A pixel keeps the bit it has when that bit already gives the colour.
		r := f.raw(frame, cell, y, i)
		ns := [2]uint8{lo, hi}
		if ns[r] == want[i] {
			bits |= uint8(r) << (7 - i)
		} else if want[i] == hi {
			bits |= 1 << (7 - i)
		}
	}
	return fliLine{hi: hi, lo: lo, bits: bits}, nil
}

// planMC encodes the 8 lines of a multicolour cell for a given colour RAM
// colour c3. ok is false when a line needs more than two colours besides the
// background and c3.
func (f *FLI) planMC(frame, cell int, want cellWant, c3 uint8) (fliPlan, bool) {
	cy := cell / 40
	p := fliPlan{c3: c3}
	for l := 0; l < 8; l++ {
		y := cy*8 + l
		bg := f.LineBackground(frame, y)
		cur := f.slots(frame, y, cell)
		hi, lo := cur[1], cur[2]
		var need []uint8
		var seen [16]bool
		for px := 0; px < 4; px++ {
			c := want[l][px]
			if c == bg || c == c3 || seen[c] {
				continue
			}
			seen[c] = true
			need = append(need, c)
		}
		if len(need) > 2 {
			return p, false
		}
		// keep the slot colours that are still needed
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
		var bits uint8
		for px := 0; px < 4; px++ {
			c := want[l][px]
			var v uint8
			ns := [4]uint8{bg, hi, lo, c3}
			r := uint8(f.raw(frame, cell, y, px))
			switch {
			case ns[r] == c:
				v = r
			case c == bg:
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
		p.lines[l] = fliLine{hi: hi, lo: lo, bits: bits}
	}
	return p, true
}

// c3Candidates are the colour RAM colours to try for a cell: the current
// one, then the colours of the cell, the most used first.
func (f *FLI) c3Candidates(frame, cell int, want cellWant) []uint8 {
	var count [16]int
	cy := cell / 40
	for l := 0; l < 8; l++ {
		bg := f.LineBackground(frame, cy*8+l)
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

// resolveMC finds the plans of the cell: one for the frame (given what it
// must show) and, when the colour RAM colour changes, one for the other
// frame so that its picture stays as it is.
func (f *FLI) resolveMC(frame, cell int, want cellWant) (plans [2]*fliPlan, err error) {
	other := 1 - frame
	var otherWant cellWant
	two := f.Frames() == 2
	if two {
		otherWant = f.wantOf(other, cell)
	}
	cur := f.ColourRAM(cell)
	for _, c3 := range f.c3Candidates(frame, cell, want) {
		p, ok := f.planMC(frame, cell, want, c3)
		if !ok {
			continue
		}
		plans[frame] = &p
		if two {
			q, ok := f.planMC(other, cell, otherWant, c3)
			if !ok {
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

// writeLine stores one raster line of a cell, touching only bytes that
// change.
func (f *FLI) writeLine(frame, y, cell int, l fliLine) {
	f.poke(PartScreen, (frame*FLIScreens+y%8)*1000+cell, l.hi<<4|l.lo)
	f.poke(PartData, f.dataOff(frame, cell, y), l.bits)
}

func (f *FLI) writePlan(frame, cell int, p fliPlan) {
	cy := cell / 40
	if f.mode.Multi() {
		if old := f.parts[PartColour][cell]; old&15 != p.c3 {
			f.poke(PartColour, cell, old&0xF0|p.c3)
		}
	}
	for l := 0; l < 8; l++ {
		f.writeLine(frame, cy*8+l, cell, p.lines[l])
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
	if f.mode == AFLI {
		w := f.wantLine(f.frame, cell, y)
		w[x%cw] = uint8(v)
		_, err := f.planAFLI(f.frame, y, cell, w)
		return withWant(err, v)
	}
	w := f.wantOf(f.frame, cell)
	w[y%8][x%cw] = uint8(v)
	_, err := f.resolveMC(f.frame, cell, w)
	return withWant(err, v)
}

func (f *FLI) wantLine(frame, cell, y int) lineWant {
	var w lineWant
	s := f.slots(frame, y, cell)
	for px := 0; px < 8; px++ {
		w[px] = s[f.raw(frame, cell, y, px)]
	}
	return w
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
	if f.mode == AFLI {
		w := f.wantLine(f.frame, cell, y)
		w[x%cw] = uint8(v)
		l, _ := f.planAFLI(f.frame, y, cell, w)
		f.writeLine(f.frame, y, cell, l)
		return nil
	}
	w := f.wantOf(f.frame, cell)
	w[y%8][x%cw] = uint8(v)
	plans, err := f.resolveMC(f.frame, cell, w)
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
	type job struct {
		cell  int
		plans [2]*fliPlan
		line  fliLine
		y     int
	}
	var jobs []job
	if f.mode == AFLI {
		lines := map[[2]int]*lineWant{}
		var order [][2]int
		for i, v := range vals {
			px, py := x+i%w, y+i/w
			if BugCell(px / cw) {
				continue
			}
			cell := (py/8)*40 + px/cw
			k := [2]int{cell, py}
			lw, ok := lines[k]
			if !ok {
				t := f.wantLine(f.frame, cell, py)
				lw = &t
				lines[k] = lw
				order = append(order, k)
			}
			lw[px%cw] = uint8(v)
		}
		for _, k := range order {
			l, err := f.planAFLI(f.frame, k[1], k[0], *lines[k])
			if err != nil {
				return conflictWant(err)
			}
			jobs = append(jobs, job{cell: k[0], y: k[1], line: l})
		}
	} else {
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
		for _, cell := range order {
			plans, err := f.resolveMC(f.frame, cell, *cells[cell])
			if err != nil {
				return conflictWant(err)
			}
			jobs = append(jobs, job{cell: cell, plans: plans})
		}
	}
	f.Begin()
	for _, j := range jobs {
		if f.mode == AFLI {
			f.writeLine(f.frame, j.y, j.cell, j.line)
			continue
		}
		for fr, p := range j.plans {
			if p != nil {
				f.writePlan(fr, j.cell, *p)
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
// frame (320x200 hires or 160x200 multicolour each). Cells (lines in AFLI)
// that need more colours than the mode can hold, and bug cells, are left empty
// and the conflicts returned; the editor marks them red. bg is the global
// background of the multicolour modes.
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
		if mode == NUFLI {
			for i := range f.parts[PartMeta] {
				f.parts[PartMeta][i] = bg
			}
		}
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
				for l := 0; l < 8; l++ {
					ln, err := f.planAFLI(fr, cy*8+l, cell, want[l])
					if err != nil {
						bad = append(bad, *err.(*Conflict))
						continue
					}
					f.writeLine(fr, cy*8+l, cell, ln)
				}
				continue
			}
			plans, err := f.resolveMC(fr, cell, want)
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
	return f, bad, nil
}
