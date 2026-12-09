package gfx

// NUFLISlots is the number of sprite colour entries of a picture: entry 0 is
// line 0, entry k (1-99) the lines 2k-1 and 2k, entry 100 line 199.
const NUFLISlots = 101

// NUFLIPlan is what a converter decides for a NUFLI picture: the colours of
// the layers, and the picture the layers are to show.
type NUFLIPlan struct {
	// Screen is the screen byte (ink in the high nibble, paper in the low
	// one) of every column and line pair 2j, 2j+1. Over the FLI bug cells
	// (columns 0-2, lines where y&6 is not 0) the VIC-II reads $FF instead
	// and the entry is ignored.
	Screen [100][40]uint8
	// Sprite is the colour of the underlay sprites 1-6 (index 0-5) in each
	// slot (see NUFLISlots).
	Sprite [NUFLISlots][6]uint8
	// Bug holds the colours of the sprites over the bug cells: sprite 0
	// ($D027), multicolour 1 ($D025), sprite 7 ($D02E), multicolour 2
	// ($D026).
	Bug [4]uint8
	// Want is the colour of every pixel (320x200) the sprite and bitmap bits
	// are to give, as far as the layers allow it.
	Want []uint8
}

// NewNUFLIFromPlan lays a plan into the NUFLI Editor's layout: the plan's
// colours are written first, then each sprite bit is chosen to give the
// pixels that share it the most of their wanted colours, then each bitmap
// bit. It returns the picture and the number of pixels that could not get
// the colour wanted (the sprites over the bug cells share their bits more
// than the plan can know).
func NewNUFLIFromPlan(p *NUFLIPlan) (*NUFLI, int, error) {
	if len(p.Want) != 320*200 {
		return nil, 0, ErrRange
	}
	n := NewNUFLI(1, 0, 11)
	img := n.parts[PartData]
	at := func(addr int) *byte { return &img[addr-NUFLILoad] }
	for i := 0; i < 6; i++ {
		for k := 0; k < NUFLISlots; k++ {
			img[0x400+mufTable(i)+k] = p.Sprite[k][i] & 15
		}
	}
	*at(0x3ff7), *at(0x3ff1), *at(0x3ff6), *at(0x3ff0) = p.Bug[0]&15, p.Bug[1]&15, p.Bug[2]&15, p.Bug[3]&15
	for y := 0; y < 200; y += 2 {
		for col := 0; col < 40; col++ {
			r, err := n.reads(col*8, y)
			if err != nil {
				return nil, 0, err
			}
			if r.vm >= 0 {
				img[r.vm-2] = p.Screen[y>>1][col]
			}
		}
	}
	n.lineColours()

	// colourOf is colour() with the three layers' bits given.
	colourOf := func(r nufReads, x, y int, bm, sb bool, mc byte) uint8 {
		c := byte(0xFF)
		if r.vm >= 0 {
			c = n.b(r.vm)
		}
		switch {
		case bm:
			return c >> 4 & 15
		case sb:
			return n.cols[y][(3+(x>>3))/6] & 15
		case r.bug >= 0 && mc != 0:
			return n.cols[y][6+mc] & 15
		}
		return c & 15
	}
	// miss counts the pixel's mismatch with the best bitmap bit.
	miss := func(r nufReads, x, y int, sb bool, mc byte) int {
		w := p.Want[y*320+x]
		if colourOf(r, x, y, false, sb, mc) == w || colourOf(r, x, y, true, sb, mc) == w {
			return 0
		}
		return 1
	}
	type pix struct {
		x, y int
		r    nufReads
	}
	// Sprite variables: the underlay bit (off, mask) and, over the bug
	// cells, the 2-bit multicolour field.
	type spriteBit struct{ off, mask int }
	users := map[spriteBit][]pix{}
	var order []spriteBit
	mcUsers := map[spriteBit][]pix{}
	var mcOrder []spriteBit
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			r, err := n.reads(x, y)
			if err != nil {
				return nil, 0, err
			}
			if r.sprite >= 0 {
				k := spriteBit{r.sprite, 1 << (^spriteX(x) & 7)}
				if _, ok := users[k]; !ok {
					order = append(order, k)
				}
				users[k] = append(users[k], pix{x, y, r})
			}
			if r.bug >= 0 {
				k := spriteBit{r.bug, 3 << (^x & 6)}
				if _, ok := mcUsers[k]; !ok {
					mcOrder = append(mcOrder, k)
				}
				mcUsers[k] = append(mcUsers[k], pix{x, y, r})
			}
		}
	}
	setSB := func(k spriteBit, v bool) {
		img[k.off-2] &^= byte(k.mask)
		if v {
			img[k.off-2] |= byte(k.mask)
		}
	}
	mcAt := func(r nufReads, x int) byte {
		if r.bug < 0 {
			return 0
		}
		return img[r.bug-2] >> (^x & 6) & 3
	}
	sbAt := func(r nufReads, x int) bool {
		return r.sprite >= 0 && img[r.sprite-2]>>(^spriteX(x)&7)&1 != 0
	}
	// Two sweeps settle the bug cells, where hires and multicolour sprite
	// bits meet; elsewhere one bit serves its pixels alone.
	for sweep := 0; sweep < 2; sweep++ {
		for _, k := range order {
			best, bestV := 1<<30, false
			for _, v := range []bool{false, true} {
				cost := 0
				for _, q := range users[k] {
					cost += miss(q.r, q.x, q.y, v, mcAt(q.r, q.x))
				}
				if cost < best {
					best, bestV = cost, v
				}
			}
			setSB(k, bestV)
		}
		for _, k := range mcOrder {
			sh := 0
			for k.mask>>sh&3 != 3 {
				sh++
			}
			best, bestV := 1<<30, 0
			for v := 0; v < 4; v++ {
				img[k.off-2] = img[k.off-2]&^byte(k.mask) | byte(v<<sh)
				cost := 0
				for _, q := range mcUsers[k] {
					cost += miss(q.r, q.x, q.y, sbAt(q.r, q.x), byte(v))
				}
				if cost < best {
					best, bestV = cost, v
				}
			}
			img[k.off-2] = img[k.off-2]&^byte(k.mask) | byte(bestV<<sh)
		}
	}
	bad := 0
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			r, err := n.reads(x, y)
			if err != nil {
				return nil, 0, err
			}
			sb, mc := sbAt(r, x), mcAt(r, x)
			w := p.Want[y*320+x]
			mask := byte(1) << (^x & 7)
			off := r.bitmap - 2
			img[off] &^= mask
			switch {
			case colourOf(r, x, y, false, sb, mc) == w:
			case colourOf(r, x, y, true, sb, mc) == w:
				img[off] |= mask
			default:
				bad++
			}
		}
	}
	if err := n.index(); err != nil {
		return nil, 0, err
	}
	n.ClearChanges()
	return n, bad, nil
}
