package gfx

import "errors"

// NUFLI is a picture in Crest's NUFLI mode ("new underlay FLI"), as the
// NUFLI Editor and NUFLIX Studio save it (.nuf): a hires bitmap of 320x200
// whose colours come from FLI screens changed every second line, under
// which six X- and Y-expanded hires sprites lay a third colour per 8x2
// block, and over the FLI bug cells at the left edge a hires and a
// multicolour sprite. Sprite colours change every two lines from tables.
//
// The model holds the file's memory image ($2000-$79FF, NUFLIImageLen
// bytes, PartData) unchanged, including the display code the editors put
// there; Render decodes it as RECOIL does (see THIRD_PARTY_NOTICES.md).
// Editing only flips bitmap and sprite bits, never colours: Set accepts a
// colour when one bitmap bit and/or one sprite bit can show it at the pixel
// without changing any other pixel.
type NUFLI struct {
	Core

	cols  [200][10]uint8 // sprite colours of each line
	users map[int][]int32
	fixed map[int]bool // bytes that hold colours and pointers: never edited

	// Origin is opaque data a file reader keeps for its writer.
	Origin any
}

// NUFLIImageLen is the size of the NUFLI memory image, NUFLILoad onwards.
const (
	NUFLIImageLen = 0x5A00
	NUFLILoad     = 0x2000
)

// ErrNUFLI reports an image whose sprite pointers point outside it.
var ErrNUFLI = errors.New("gfx: NUFLI sprite pointer outside the picture")

// NewNUFLIFrom builds a picture from the memory image of a .nuf file.
func NewNUFLIFrom(img []byte) (*NUFLI, error) {
	if len(img) != NUFLIImageLen {
		return nil, ErrRange
	}
	n := &NUFLI{}
	n.init(PartData)
	n.parts[PartData] = append([]byte(nil), img...)
	n.lineColours()
	if err := n.index(); err != nil {
		return nil, err
	}
	n.ClearChanges()
	return n, nil
}

// b is the byte at a RECOIL file offset (the file has a 2-byte load address).
func (n *NUFLI) b(off int) byte { return n.parts[PartData][off-2] }

func mufTable(i int) int { return (i&6)<<9 + (i&1)<<7 }

// nufVM is the file offset of the screen of line y: bank 1 screens down to
// line 127, then bank 0.
func nufVM(y int) int {
	if y < 128 {
		return 0x2002 + (^y>>1&7)<<10
	}
	k := y >> 1
	if y >= 168 {
		k++
	}
	return 2 + (k&3)<<10
}

func (n *NUFLI) lineColours() {
	var sc [10]uint8
	sc[0] = n.b(0x1ff9)
	for i := 0; i < 6; i++ {
		sc[1+i] = n.b(0x402 + mufTable(i))
	}
	sc[7], sc[8], sc[9] = n.b(0x1ff3), n.b(0x1ff8), n.b(0x1ff2)
	for y := 0; y < 200; y++ {
		if y > 0 {
			for i := 0; i < 6; i++ {
				v := n.b(0x402 + mufTable(i) + (y+1)>>1)
				first := 0
				if i == 0 {
					first = 1
				}
				switch v >> 4 {
				case 0:
					if y&1 != 0 {
						sc[1+i] = v
					}
				case 5:
					if y&1 == first {
						sc[7] = v
					}
				case 6:
					if y&1 == first {
						sc[9] = v
					}
				case 7:
					if y&1 == first {
						sc[0] = v
					}
				case 14:
					if y&1 == first {
						sc[8] = v
					}
				}
			}
		}
		n.cols[y] = sc
	}
}

// reads are the file offsets a pixel's colour may depend on: screen byte,
// bitmap byte, underlay sprite byte and bug sprite byte (-1: none).
type nufReads struct{ vm, bitmap, sprite, bug int }

func (n *NUFLI) reads(x, y int) (r nufReads, err error) {
	vm := nufVM(y)
	col := x >> 3
	off := (y&^7)*5 + col
	r = nufReads{vm: vm + off, sprite: -1, bug: -1}
	if col < 3 && y&6 != 0 {
		r.vm = -1 // the FLI bug: $FF
	}
	if y < 128 {
		r.bitmap = 0x4002 + off<<3 + y&7
	} else {
		r.bitmap = 2 + off<<3 + y&7
	}
	if col >= 39 {
		return r, nil
	}
	bank := 128 - (y&128)<<1
	// The sprites are Y-expanded and moved down every 21 rows; the data
	// wraps within the 64 bytes of a sprite.
	row := ((y + 47) >> 1) * 3
	if y >= 165 {
		row += 2
	} else if y >= 123 {
		row++
	}
	s := (3 + col) / 6
	p := bank + int(n.b(vm+0x3f8+s))
	if p < 0 || p >= 360 {
		return r, ErrNUFLI
	}
	sx := x
	if col >= 3 {
		sx = ((x - 24) >> 1) % 24
	}
	r.sprite = 2 + p<<6 + (row+sx>>3)&63
	if col < 3 {
		p = bank + int(n.b(vm+0x3ff))
		if p < 0 || p >= 360 {
			return r, ErrNUFLI
		}
		r.bug = 2 + p<<6 + (row+col)&63
	}
	return r, nil
}

// colour decodes one pixel.
func (n *NUFLI) colour(x, y int) uint8 {
	r, err := n.reads(x, y)
	if err != nil {
		return 0
	}
	c := byte(0xFF)
	if r.vm >= 0 {
		c = n.b(r.vm)
	}
	if n.b(r.bitmap)>>(^x&7)&1 != 0 {
		return c >> 4 & 15
	}
	if r.sprite >= 0 {
		col := x >> 3
		sx := x
		if col >= 3 {
			sx = ((x - 24) >> 1) % 24
		}
		if n.b(r.sprite)>>(^sx&7)&1 != 0 {
			return n.cols[y][(3+col)/6] & 15
		}
		if r.bug >= 0 {
			if v := n.b(r.bug) >> (^x & 6) & 3; v != 0 {
				return n.cols[y][6+v] & 15
			}
		}
	}
	return c & 15
}

// index records which pixels read which bytes, and which bytes hold
// colours and pointers.
func (n *NUFLI) index() error {
	n.users = map[int][]int32{}
	n.fixed = map[int]bool{0x1ff9: true, 0x1ff3: true, 0x1ff8: true, 0x1ff2: true}
	for i := 0; i < 6; i++ {
		for k := 0; k <= 100; k++ {
			n.fixed[0x402+mufTable(i)+k] = true
		}
	}
	for y := 0; y < 200; y++ {
		vm := nufVM(y)
		for s := 0; s < 8; s++ {
			n.fixed[vm+0x3f8+s] = true
		}
		for x := 0; x < 320; x++ {
			r, err := n.reads(x, y)
			if err != nil {
				return err
			}
			if r.vm >= 0 {
				n.fixed[r.vm] = true
			}
			px := int32(y*320 + x)
			for _, o := range []int{r.bitmap, r.sprite, r.bug} {
				if o >= 0 {
					if u := n.users[o]; len(u) == 0 || u[len(u)-1] != px {
						n.users[o] = append(u, px)
					}
				}
			}
		}
	}
	return nil
}

// Kind names the data type for the clipboard.
func (n *NUFLI) Kind() string { return "nufli" }

// Size is 320x200 hires pixels.
func (n *NUFLI) Size() (int, int) { return 320, 200 }

// PixelW is 1: NUFLI is hires.
func (n *NUFLI) PixelW() int { return 1 }

// At returns the colour at (x, y), or -1 outside.
func (n *NUFLI) At(x, y int) int {
	if !inGrid(n, x, y) {
		return -1
	}
	return int(n.colour(x, y))
}

// Render returns the colour of every pixel (320x200).
func (n *NUFLI) Render() []uint8 {
	out := make([]uint8, 320*200)
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			out[y*320+x] = n.colour(x, y)
		}
	}
	return out
}

// Image returns a copy of the memory image.
func (n *NUFLI) Image() []byte { return n.Bytes(PartData) }

type nufEdit struct{ off, val int }

// plan finds the bit flips that make (x, y) show v and change nothing else.
func (n *NUFLI) plan(x, y, v int) ([]nufEdit, error) {
	if n.At(x, y) == v {
		return nil, nil
	}
	r, _ := n.reads(x, y)
	img := n.parts[PartData]
	var singles []nufEdit
	singles = append(singles, nufEdit{r.bitmap, int(n.b(r.bitmap) ^ 1<<(^x&7))})
	col := x >> 3
	if r.sprite >= 0 {
		sx := x
		if col >= 3 {
			sx = ((x - 24) >> 1) % 24
		}
		singles = append(singles, nufEdit{r.sprite, int(n.b(r.sprite) ^ 1<<(^sx&7))})
	}
	if r.bug >= 0 {
		sh := uint(^x & 6)
		for pv := 0; pv < 4; pv++ {
			singles = append(singles, nufEdit{r.bug, int(n.b(r.bug)&^(3<<sh) | byte(pv)<<sh)})
		}
	}
	var tries [][]nufEdit
	for _, e := range singles {
		tries = append(tries, []nufEdit{e})
	}
	for _, e := range singles[1:] {
		tries = append(tries, []nufEdit{singles[0], e})
	}
	for _, t := range tries {
		if n.fits(t, x, y, v, img) {
			return t, nil
		}
	}
	return nil, &Conflict{CellX: col, CellY: y, Colours: []uint8{uint8(v)}, Limit: 3, Want: uint8(v)}
}

// fits tries the edits and checks that only (x, y) changes, to v.
func (n *NUFLI) fits(t []nufEdit, x, y, v int, img []byte) bool {
	type saved struct{ off, val int }
	var undo []saved
	seen := map[int32]bool{}
	var px []int32
	for _, e := range t {
		if n.fixed[e.off] || e.off < 2 || e.off-2 >= len(img) {
			return false
		}
		for _, p := range n.users[e.off] {
			if !seen[p] {
				seen[p] = true
				px = append(px, p)
			}
		}
	}
	before := make([]uint8, len(px))
	for i, p := range px {
		before[i] = n.colour(int(p%320), int(p/320))
	}
	for _, e := range t {
		undo = append(undo, saved{e.off, int(img[e.off-2])})
		img[e.off-2] = byte(e.val)
	}
	ok := true
	for i, p := range px {
		c := n.colour(int(p%320), int(p/320))
		if int(p) == y*320+x {
			ok = ok && int(c) == v
		} else if c != before[i] {
			ok = false
		}
	}
	for i := len(undo) - 1; i >= 0; i-- {
		img[undo[i].off-2] = byte(undo[i].val)
	}
	return ok
}

// Check says whether Set(x, y, v) would work.
func (n *NUFLI) Check(x, y, v int) error {
	if !inGrid(n, x, y) || v < 0 || v > 15 {
		return ErrRange
	}
	_, err := n.plan(x, y, v)
	return err
}

// Set changes one pixel by flipping bitmap or sprite bits.
func (n *NUFLI) Set(x, y, v int) error {
	if !inGrid(n, x, y) || v < 0 || v > 15 {
		return ErrRange
	}
	t, err := n.plan(x, y, v)
	if err != nil {
		return err
	}
	n.Begin()
	for _, e := range t {
		n.poke(PartData, e.off-2, byte(e.val))
	}
	n.End()
	return nil
}

// Write sets the w*h pixels at (x, y), all or nothing.
func (n *NUFLI) Write(x, y, w, h int, vals []int) error {
	if w < 0 || h < 0 || len(vals) != w*h || x < 0 || y < 0 || x+w > 320 || y+h > 200 {
		return ErrRange
	}
	n.Begin()
	for i, v := range vals {
		if err := n.Set(x+i%w, y+i/w, v); err != nil {
			n.Abort()
			return err
		}
	}
	n.End()
	return nil
}
