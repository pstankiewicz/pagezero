package gfx

import (
	"fmt"
	"sort"
	"strconv"
)

// Painting a NUFLI picture is a small search. A pixel's colour comes from
// its bitmap bit, the sprite bits over it and the colours of its screen
// byte. A sprite bit is shared: an underlay bit is two pixels wide, the
// multicolour sprite over the FLI bug cells has 2-bit pixels, and a screen
// byte colours an 8x2 cell. Bitmap bits belong to one pixel each, so once
// the sprite bits and screen colours are chosen, each pixel's bitmap bit can
// be chosen on its own to give the pixel its colour, if either value does.
// The search tries the settings of the sprite bits and screen colours the
// painted pixels read, fewest changes first (colours only when bits are not
// enough), completes each setting with bitmap bits and keeps the one that
// gives the painted pixels their colours, keeps every other pixel's and
// changes the fewest bits. The sprite colour tables and pointers are never
// changed: the displayer's timing depends on them.

// nufVar is bits of one byte a paint may set: a sprite bit, the 2-bit value
// of the multicolour sprite, or one colour (nibble) of a screen byte. vals
// are the values to try, the current one first.
type nufVar struct {
	off  int
	mask byte
	vals []byte
	slot bool
}

type nufEdit struct {
	off int
	val byte
}

// nufTry is the outcome of one setting.
type nufTry struct {
	edits []nufEdit
	flips int     // bitmap bits changed
	right bool    // the painted pixels get their colours
	bad   []int32 // other pixels that would change
	slot  bool    // a screen colour changes
}

// spriteX is the sprite pixel (bit) column a picture pixel reads: the
// underlay sprites are X-expanded, the sprites over the bug cells are not.
func spriteX(x int) int {
	if x >= 24 {
		return ((x - 24) >> 1) % 24
	}
	return x
}

func pixelXY(p int32) (int, int) { return int(p % 320), int(p / 320) }

// plan finds the changes that give the pixels of want (y*320+x: colour)
// their colours and leave every other pixel as it is.
func (n *NUFLI) plan(want map[int32]uint8) ([]nufEdit, error) {
	targets := make([]int32, 0, len(want))
	same := true
	for p, c := range want {
		targets = append(targets, p)
		x, y := pixelXY(p)
		same = same && n.colour(x, y) == c
	}
	if same {
		return nil, nil
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i] < targets[j] })
	img := n.parts[PartData]
	var vars []nufVar
	fixedHit := false
	add := func(off int, mask, val byte, slot bool) {
		if off < 2 || off-2 >= len(img) || n.fixed[off] || (!slot && n.screen[off]) {
			fixedHit = true
			return
		}
		val &= mask
		for i := range vars {
			if vars[i].off == off && vars[i].mask == mask {
				for _, v := range vars[i].vals {
					if v == val {
						return
					}
				}
				vars[i].vals = append(vars[i].vals, val)
				return
			}
		}
		cur := n.b(off) & mask
		vals := []byte{cur}
		if val != cur {
			vals = append(vals, val)
		}
		vars = append(vars, nufVar{off: off, mask: mask, vals: vals, slot: slot})
	}
	sprites := func(x, y int) {
		r, err := n.reads(x, y)
		if err != nil || r.sprite < 0 {
			return
		}
		add(r.sprite, 1<<(^spriteX(x)&7), ^n.b(r.sprite), false)
		if r.bug >= 0 {
			sh := uint(^x & 6)
			for v := byte(0); v < 4; v++ {
				add(r.bug, 3<<sh, v<<sh, false)
			}
		}
	}
	for _, p := range targets {
		x, y := pixelXY(p)
		sprites(x, y)
		if x < 24 {
			// The multicolour pixel covers the hires sprite's two.
			sprites(x^1, y)
		}
	}
	for _, p := range targets {
		x, y := pixelXY(p)
		if r, _ := n.reads(x, y); r.vm >= 0 {
			for c := byte(0); c < 16; c++ {
				add(r.vm, 0xf0, c<<4, true)
				add(r.vm, 0x0f, c, true)
			}
		}
	}
	var spr, slots []nufVar
	for _, v := range vars {
		if v.slot {
			slots = append(slots, v)
		} else {
			spr = append(spr, v)
		}
	}

	// The colours now of every pixel a setting may change.
	before := map[int32]uint8{}
	var keys []int32
	note := func(p int32) {
		if _, ok := before[p]; !ok {
			x, y := pixelXY(p)
			before[p] = n.colour(x, y)
			keys = append(keys, p)
		}
	}
	for _, p := range targets {
		note(p)
	}
	for _, v := range vars {
		for _, p := range n.users[v.off] {
			note(p)
		}
	}
	for _, p := range append([]int32(nil), keys...) {
		x, y := pixelXY(p)
		r, _ := n.reads(x, y)
		for _, q := range n.users[r.bitmap] {
			note(q)
		}
	}

	// The settings of the sprite bits, by how many they change.
	total := 1
	for _, v := range spr {
		total *= len(v.vals)
	}
	byChanges := make([][][]int, len(spr)+1)
	for i := 0; i < total; i++ {
		digits := make([]int, len(spr))
		k, changes := i, 0
		for j, v := range spr {
			digits[j] = k % len(v.vals)
			k /= len(v.vals)
			if digits[j] != 0 {
				changes++
			}
		}
		byChanges[changes] = append(byChanges[changes], digits)
	}
	// No colour change, or one.
	type slotOpt struct{ v, val int }
	levels := [2][]slotOpt{{{-1, 0}}}
	for i, v := range slots {
		for j := 1; j < len(v.vals); j++ {
			levels[1] = append(levels[1], slotOpt{i, j})
		}
	}

	var best *nufTry
	for _, opts := range levels {
		for _, combos := range byChanges {
			var found *nufTry
			for _, digits := range combos {
				for _, o := range opts {
					var sv *nufVar
					var sval byte
					if o.v >= 0 {
						sv, sval = &slots[o.v], slots[o.v].vals[o.val]
					}
					t := n.try(want, before, spr, digits, sv, sval)
					if t.right && len(t.bad) == 0 {
						if found == nil || t.flips < found.flips {
							found = &t
						}
					} else if t.right && (best == nil || len(t.bad) < len(best.bad)) {
						best = &t
					}
				}
			}
			if found != nil {
				return found.edits, nil
			}
		}
	}
	return nil, n.refusal(want, targets, best, fixedHit)
}

// try applies one setting, completes it with bitmap bits and reports the
// outcome; the picture is left as it was.
func (n *NUFLI) try(want, before map[int32]uint8, spr []nufVar, digits []int, sv *nufVar, sval byte) nufTry {
	img := n.parts[PartData]
	var saved []nufEdit
	set := func(off int, v byte) {
		found := false
		for _, s := range saved {
			if s.off == off {
				found = true
				break
			}
		}
		if !found {
			saved = append(saved, nufEdit{off, img[off-2]})
		}
		img[off-2] = v
	}
	for j, d := range digits {
		if d != 0 {
			v := spr[j]
			set(v.off, img[v.off-2]&^v.mask|v.vals[d])
		}
	}
	t := nufTry{right: true, slot: sv != nil}
	if sv != nil {
		set(sv.off, img[sv.off-2]&^sv.mask|sval)
	}
	desired := func(p int32) (uint8, bool) {
		if c, ok := want[p]; ok {
			return c, true
		}
		c, ok := before[p]
		return c, ok
	}
	bad := map[int32]bool{}
	fail := func(p int32) {
		if _, ok := want[p]; ok {
			t.right = false
		} else if !bad[p] {
			bad[p] = true
			t.bad = append(t.bad, p)
		}
	}
	// Give each pixel its colour with its bitmap bit.
	seen := map[int32]bool{}
	var px []int32
	for p := range want {
		seen[p] = true
		px = append(px, p)
	}
	for _, s := range saved {
		for _, p := range n.users[s.off] {
			if !seen[p] {
				seen[p] = true
				px = append(px, p)
			}
		}
	}
	sort.Slice(px, func(i, j int) bool { return px[i] < px[j] })
	for _, p := range px {
		x, y := pixelXY(p)
		d, ok := desired(p)
		if !ok {
			fail(p)
			continue
		}
		if n.colour(x, y) == d {
			continue
		}
		r, _ := n.reads(x, y)
		bo := r.bitmap
		if n.fixed[bo] || n.screen[bo] {
			fail(p)
			continue
		}
		bit := byte(1) << (^x & 7)
		set(bo, img[bo-2]^bit)
		if n.colour(x, y) != d {
			set(bo, img[bo-2]^bit)
			fail(p)
			continue
		}
		t.flips++
	}
	// Check every pixel that reads a changed byte: a bitmap byte may be
	// sprite data too.
	for _, s := range saved {
		if img[s.off-2] == s.val {
			continue
		}
		t.edits = append(t.edits, nufEdit{s.off, img[s.off-2]})
		for _, p := range n.users[s.off] {
			x, y := pixelXY(p)
			if d, ok := desired(p); !ok || n.colour(x, y) != d {
				fail(p)
			}
		}
	}
	for p, c := range want {
		x, y := pixelXY(p)
		if n.colour(x, y) != c {
			t.right = false
		}
	}
	for i := len(saved) - 1; i >= 0; i-- {
		img[saved[i].off-2] = saved[i].val
	}
	return t
}

// refusal says why no setting works, from the one that comes closest.
func (n *NUFLI) refusal(want map[int32]uint8, targets []int32, best *nufTry, fixedHit bool) error {
	if best == nil {
		if fixedHit {
			return constraint("gfx_rule_nufli_fixed",
				"the bits there are also sprite colours or pointers of the picture", "")
		}
		x, y := pixelXY(targets[0])
		c := int(want[targets[0]])
		return constraint("gfx_rule_nufli_colour",
			fmt.Sprintf("colour %d cannot be shown at (%d,%d): it is not a colour of the cell or of the sprites over it", c, x, y),
			strconv.Itoa(c))
	}
	bx, by := pixelXY(best.bad[0])
	br, _ := n.reads(bx, by)
	for _, p := range targets {
		x, y := pixelXY(p)
		if y == by && x>>1 == bx>>1 {
			return constraint("gfx_rule_nufli_pair",
				fmt.Sprintf("a sprite bit covers two pixels: pixel (%d,%d) would change too", bx, by), "")
		}
	}
	if best.slot {
		for _, p := range targets {
			x, y := pixelXY(p)
			if r, _ := n.reads(x, y); r.vm >= 0 && r.vm == br.vm {
				c := int(want[p])
				return constraint("gfx_rule_nufli_cell",
					fmt.Sprintf("colour %d is not a colour of the cell and the cell's two colours are both in use", c),
					strconv.Itoa(c))
			}
		}
	}
	return constraint("gfx_rule_nufli_shared",
		fmt.Sprintf("the sprite bits are shown on line %d too: pixel (%d,%d) would change", by, bx, by),
		strconv.Itoa(by))
}

// Check says whether Set(x, y, v) would work.
func (n *NUFLI) Check(x, y, v int) error {
	if !inGrid(n, x, y) || v < 0 || v > 15 {
		return ErrRange
	}
	_, err := n.plan(map[int32]uint8{int32(y*320 + x): uint8(v)})
	return err
}

// Set changes one pixel, making the fewest changes that give it colour v
// and leave every other pixel as it is (see plan).
func (n *NUFLI) Set(x, y, v int) error {
	if !inGrid(n, x, y) || v < 0 || v > 15 {
		return ErrRange
	}
	return n.paint(map[int32]uint8{int32(y*320 + x): uint8(v)})
}

func (n *NUFLI) paint(want map[int32]uint8) error {
	t, err := n.plan(want)
	if err != nil {
		return err
	}
	n.Begin()
	for _, e := range t {
		n.poke(PartData, e.off-2, e.val)
	}
	n.End()
	return nil
}

// Paint sets pixel (x, y) to colour v as one undo step and returns the
// bytes it changed (see Painter).
func (n *NUFLI) Paint(x, y, v int) ([]Edit, error) {
	return n.trial(func() error { return n.Set(x, y, v) }, true)
}

// PaintPreview returns what Paint would change, changing nothing.
func (n *NUFLI) PaintPreview(x, y, v int) ([]Edit, error) {
	return n.trial(func() error { return n.Set(x, y, v) }, false)
}

// Write sets the w*h pixels at (x, y), all or nothing. The pixels that
// share sprite bits (two across, the two lines of a sprite row) are
// painted together when they are in the area, so an area can take the
// underlay colour where a single pixel could not.
func (n *NUFLI) Write(x, y, w, h int, vals []int) error {
	if w < 0 || h < 0 || len(vals) != w*h || x < 0 || y < 0 || x+w > 320 || y+h > 200 {
		return ErrRange
	}
	for _, v := range vals {
		if v < 0 || v > 15 {
			return ErrRange
		}
	}
	blocks := map[[2]int]map[int32]uint8{}
	var order [][2]int
	for i, v := range vals {
		px, py := x+i%w, y+i/w
		k := [2]int{(py + 1) >> 1, px >> 1}
		b, ok := blocks[k]
		if !ok {
			b = map[int32]uint8{}
			blocks[k] = b
			order = append(order, k)
		}
		b[int32(py*320+px)] = uint8(v)
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i][0] != order[j][0] {
			return order[i][0] < order[j][0]
		}
		return order[i][1] < order[j][1]
	})
	_, err := n.trial(func() error {
		for _, k := range order {
			if err := n.paintBlock(blocks[k]); err != nil {
				return err
			}
		}
		return nil
	}, true)
	return err
}

// paintBlock paints the pixels of a block together, or when that fails
// (the search changes at most one screen colour, and the pixels of a block
// may need two) line by line, and then pixel by pixel.
func (n *NUFLI) paintBlock(b map[int32]uint8) error {
	err := n.paint(b)
	if err == nil {
		return nil
	}
	lines := map[int32]map[int32]uint8{}
	for p, c := range b {
		l := lines[p/320]
		if l == nil {
			l = map[int32]uint8{}
			lines[p/320] = l
		}
		l[p] = c
	}
	if len(lines) > 1 {
		ys := make([]int32, 0, len(lines))
		for y := range lines {
			ys = append(ys, y)
		}
		sort.Slice(ys, func(i, j int) bool { return ys[i] < ys[j] })
		_, err = n.trial(func() error {
			for _, y := range ys {
				if err := n.paint(lines[y]); err != nil {
					return err
				}
			}
			return nil
		}, true)
		if err == nil {
			return nil
		}
	}
	if len(b) == 1 {
		return err
	}
	ps := make([]int32, 0, len(b))
	for p := range b {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i] < ps[j] })
	_, err2 := n.trial(func() error {
		for _, p := range ps {
			if err := n.paint(map[int32]uint8{p: b[p]}); err != nil {
				return err
			}
		}
		return nil
	}, true)
	return err2 // the pixel that cannot be painted
}
