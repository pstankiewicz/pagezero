package gfx

// Bitmap sizes.
const (
	BitmapBytes = 8000 // 40x25 cells of 8 bytes
	BitmapH     = 200
)

// Bitmap is a hires (320x200, 2 colours per 8x8 cell) or multicolour
// (160x200, background + 3 colours per 4x8 cell) bitmap. Values are C64
// colours 0-15. The colour limit of a cell is enforced: Check/Set refuse a
// colour the cell cannot hold and return a *Conflict.
//
// Hires cell: screen RAM high nibble colours the 1 bits, low nibble the 0
// bits. Multicolour cell: bit pair 00 is the global background (regs[1]),
// 01 the screen RAM high nibble, 10 its low nibble, 11 the colour RAM nibble.
type Bitmap struct {
	Core
	multi bool

	// Origin is opaque data a file reader keeps (unknown header or tail
	// bytes) so that its writer can restore what the model cannot express.
	Origin any
}

// NewBitmap returns an empty bitmap: every pixel is colour 0 and the cell
// colours are white/black (hires) or white, light grey, grey (multicolour).
func NewBitmap(multi bool) *Bitmap {
	b := &Bitmap{multi: multi}
	b.init(PartData, PartScreen, PartColour, PartRegs)
	b.parts[PartData] = make([]byte, BitmapBytes)
	b.parts[PartScreen] = make([]byte, Cells)
	b.parts[PartRegs] = make([]byte, 5)
	if multi {
		b.parts[PartColour] = make([]byte, Cells)
	} else {
		b.parts[PartColour] = nil
	}
	return b
}

// NewBitmapFrom builds a bitmap from file parts. colour is ignored (may be
// nil) for hires. Bytes are kept as given, upper nibbles of colour RAM and of
// the border and background bytes included, so a file saved again is
// unchanged; the accessors ignore the upper nibbles.
func NewBitmapFrom(multi bool, bitmap, screen, colour []byte, border, bg byte) (*Bitmap, error) {
	b := NewBitmap(multi)
	if err := b.replace(PartData, bitmap); err != nil {
		return nil, err
	}
	if err := b.replace(PartScreen, screen); err != nil {
		return nil, err
	}
	if multi {
		if err := b.replace(PartColour, colour); err != nil {
			return nil, err
		}
	}
	b.parts[PartRegs][0], b.parts[PartRegs][1] = border, bg // raw: upper nibbles are kept
	b.markAll(PartRegs)
	b.ClearChanges()
	return b, nil
}

// Multi reports whether this is a multicolour bitmap.
func (b *Bitmap) Multi() bool { return b.multi }

// Border returns the border colour.
func (b *Bitmap) Border() uint8 { return b.parts[PartRegs][0] & 15 }

// SetBorder sets the border colour.
func (b *Bitmap) SetBorder(c uint8) error {
	if c > 15 {
		return ErrRange
	}
	b.poke(PartRegs, 0, c)
	return nil
}

// Background returns the global background ($D021, multicolour only).
func (b *Bitmap) Background() uint8 { return b.parts[PartRegs][1] & 15 }

// SetBackground sets the global background; 00 pixels change colour.
func (b *Bitmap) SetBackground(c uint8) error {
	if c > 15 {
		return ErrRange
	}
	b.poke(PartRegs, 1, c)
	return nil
}

func (b *Bitmap) cellW() int {
	if b.multi {
		return 4
	}
	return 8
}

func (b *Bitmap) Kind() string {
	if b.multi {
		return "bitmap-mc"
	}
	return "bitmap-hires"
}
func (b *Bitmap) Size() (int, int) { return 40 * b.cellW(), BitmapH }
func (b *Bitmap) PixelW() int {
	if b.multi {
		return 2
	}
	return 1
}

// slots returns the colour of each pixel value of a cell (hires: 2 values,
// multicolour: 4, value 0 being the background).
func (b *Bitmap) slots(cell int) (s [4]uint8) {
	sc := b.parts[PartScreen][cell]
	if b.multi {
		s[0], s[1], s[2], s[3] = b.Background(), sc>>4, sc&15, b.parts[PartColour][cell]&15
	} else {
		s[0], s[1] = sc&15, sc>>4
	}
	return
}

func (b *Bitmap) slotCount() int {
	if b.multi {
		return 4
	}
	return 2
}

func (b *Bitmap) rawAt(cell, px, py int) int {
	by := b.parts[PartData][cell*8+py]
	if b.multi {
		return int(by>>(6-2*px)) & 3
	}
	return int(by>>(7-px)) & 1
}

// At returns the colour at (x, y), or -1 outside.
func (b *Bitmap) At(x, y int) int {
	if !inGrid(b, x, y) {
		return -1
	}
	cw := b.cellW()
	cell := (y/8)*40 + x/cw
	return int(b.slots(cell)[b.rawAt(cell, x%cw, y%8)])
}

// cellColours returns the colours of every pixel of a cell, row by row.
func (b *Bitmap) cellColours(cell int) []uint8 {
	cw := b.cellW()
	s := b.slots(cell)
	out := make([]uint8, cw*8)
	for py := 0; py < 8; py++ {
		for px := 0; px < cw; px++ {
			out[py*cw+px] = s[b.rawAt(cell, px, py)]
		}
	}
	return out
}

// plan is a resolved re-encoding of a cell.
type plan struct {
	vals  []uint8 // pixel values (slots)
	slots [4]uint8
}

// resolve finds slot values and slot colours for a cell that must show the
// colours want. It reuses existing slot colours where it can, so unchanged
// cells keep their bytes. On failure it returns a *Conflict.
func (b *Bitmap) resolve(cell int, want []uint8) (plan, error) {
	n := b.slotCount()
	first := 0
	if b.multi {
		first = 1 // slot 0 is the global background
	}
	cur := b.slots(cell)
	cw := b.cellW()
	p := plan{vals: make([]uint8, len(want)), slots: cur}
	var order []uint8
	var seen [16]bool
	for _, c := range want {
		if !seen[c] && !(b.multi && c == cur[0]) {
			seen[c] = true
			order = append(order, c)
		}
	}
	limit := n - first
	var choice [16]int8
	for i := range choice {
		choice[i] = -1
	}
	var used [4]bool
	for _, c := range order {
		best := -1
		for s := first; s < n; s++ {
			if cur[s] != c || used[s] {
				continue
			}
			if best < 0 {
				best = s
			}
			// prefer a slot some pixel of this colour sits in now
			for i, w := range want {
				if w == c && b.rawAt(cell, i%cw, i/cw) == s {
					best = s
					break
				}
			}
		}
		if best >= 0 {
			choice[c], used[best] = int8(best), true
		}
	}
	for _, c := range order {
		if choice[c] >= 0 {
			continue
		}
		s := first
		for s < n && used[s] {
			s++
		}
		if s >= n {
			return p, &Conflict{CellX: cell % 40, CellY: cell / 40, Colours: order, Limit: limit}
		}
		choice[c], used[s], p.slots[s] = int8(s), true, c
	}
	for i, c := range want {
		if b.multi && c == cur[0] {
			p.vals[i] = 0
			continue
		}
		p.vals[i] = uint8(choice[c])
	}
	return p, nil
}

// writeCell stores a resolved plan, touching only bytes that change.
func (b *Bitmap) writeCell(cell int, p plan) {
	cw := b.cellW()
	if b.multi {
		b.poke(PartScreen, cell, p.slots[1]<<4|p.slots[2])
		// keep the unused upper nibble of colour RAM unless the colour changes
		if old := b.parts[PartColour][cell]; old&15 != p.slots[3] {
			b.poke(PartColour, cell, old&0xF0|p.slots[3])
		}
	} else {
		b.poke(PartScreen, cell, p.slots[1]<<4|p.slots[0])
	}
	for py := 0; py < 8; py++ {
		var by byte
		for px := 0; px < cw; px++ {
			v := p.vals[py*cw+px]
			if b.multi {
				by |= v << (6 - 2*px)
			} else {
				by |= v << (7 - px)
			}
		}
		b.poke(PartData, cell*8+py, by)
	}
}

func (b *Bitmap) Check(x, y, v int) error {
	if !inGrid(b, x, y) || v < 0 || v > 15 {
		return ErrRange
	}
	cw := b.cellW()
	cell := (y/8)*40 + x/cw
	want := b.cellColours(cell)
	want[(y%8)*cw+x%cw] = uint8(v)
	_, err := b.resolve(cell, want)
	return withWant(err, v)
}

func withWant(err error, v int) error {
	if c, ok := err.(*Conflict); ok {
		c.Want = uint8(v)
	}
	return err
}

func (b *Bitmap) Set(x, y, v int) error {
	if !inGrid(b, x, y) || v < 0 || v > 15 {
		return ErrRange
	}
	if b.At(x, y) == v {
		return nil
	}
	cw := b.cellW()
	cell := (y/8)*40 + x/cw
	want := b.cellColours(cell)
	want[(y%8)*cw+x%cw] = uint8(v)
	p, err := b.resolve(cell, want)
	if err != nil {
		return withWant(err, v)
	}
	b.writeCell(cell, p)
	return nil
}

func (b *Bitmap) Write(x, y, w, h int, vals []int) error {
	cvw, cvh := b.Size()
	if w < 0 || h < 0 || len(vals) != w*h || x < 0 || y < 0 || x+w > cvw || y+h > cvh {
		return ErrRange
	}
	for _, v := range vals {
		if v < 0 || v > 15 {
			return ErrRange
		}
	}
	cw := b.cellW()
	type job struct {
		cell int
		p    plan
	}
	var jobs []job
	cells := map[int][]uint8{}
	var order []int
	for i, v := range vals {
		px, py := x+i%w, y+i/w
		cell := (py/8)*40 + px/cw
		want, ok := cells[cell]
		if !ok {
			want = b.cellColours(cell)
			cells[cell] = want
			order = append(order, cell)
		}
		want[(py%8)*cw+px%cw] = uint8(v)
	}
	for _, cell := range order {
		p, err := b.resolve(cell, cells[cell])
		if err != nil {
			if c, ok := err.(*Conflict); ok && len(c.Colours) > 0 {
				c.Want = c.Colours[len(c.Colours)-1]
			}
			return err
		}
		jobs = append(jobs, job{cell, p})
	}
	b.Begin()
	for _, j := range jobs {
		b.writeCell(j.cell, j.p)
	}
	b.End()
	return nil
}

// FromColours builds a bitmap from an image of colour indexes (w*h, 320x200
// hires or 160x200 multicolour). Cells that need more colours than they can
// hold are left empty and reported as conflicts; this is how an editor marks
// them red after an import. For multicolour, bg is the global background.
func FromColours(multi bool, img []uint8, bg uint8) (*Bitmap, []Conflict, error) {
	b := NewBitmap(multi)
	w, h := b.Size()
	if len(img) != w*h || bg > 15 {
		return nil, nil, ErrRange
	}
	for _, c := range img {
		if c > 15 {
			return nil, nil, ErrRange
		}
	}
	if multi {
		b.parts[PartRegs][1] = bg
	}
	cw := b.cellW()
	var bad []Conflict
	for cell := 0; cell < Cells; cell++ {
		want := make([]uint8, cw*8)
		for py := 0; py < 8; py++ {
			for px := 0; px < cw; px++ {
				want[py*cw+px] = img[((cell/40)*8+py)*w+(cell%40)*cw+px]
			}
		}
		p, err := b.resolve(cell, want)
		if err != nil {
			c := err.(*Conflict)
			bad = append(bad, *c)
			continue
		}
		b.writeCell(cell, p)
	}
	b.ClearHistory()
	return b, bad, nil
}
