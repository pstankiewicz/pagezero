package vicii

import "image/color"

// This file is the pixel side of the VIC-II: a Renderer that is fed the
// per-cycle state of the timing model (Chip.Tick) together with the register
// file and the memory the VIC sees, and that draws a frame of palette indices.
//
// It is the "fast and less accurate" renderer of the built-in emulator (see
// docs/emulator.md), not a pixel exact model. What it does:
//
//   - c-accesses (video matrix and colour RAM) in the cycles the timing model
//     marks AccC, g-accesses in the cycles it marks AccG (including the idle
//     accesses to $3FFF or, with ECM, $39FF), p- and s-accesses of the
//     sprites in the cycles it marks AccP and AccS, all through VideoBus.
//   - Eight pixels per cycle. The graphics of a cycle are the g-access of the
//     previous cycle (the VIC shows the data it fetched in cycle 16 from X=24,
//     the first pixel of the 40 columns, i.e. in cycle 17), shifted right by
//     XSCROLL. The registers are read once per cycle, so a colour change shows
//     from the cycle it was written (raster bars work), but not in the middle
//     of an 8 pixel group.
//   - All modes: standard text, multicolour text, standard bitmap,
//     multicolour bitmap, ECM text, and the three invalid combinations
//     (black, with the foreground bits the real chip would have, so the
//     collisions work).
//   - The borders from the flip-flops of the timing model (FlagMainBorder,
//     FlagVBorder). The comparators work in whole cycles; for CSEL=0 the
//     renderer moves the edge by one pixel (the real chip switches at X=31
//     and X=335, not at the start of a cycle).
//   - Sprites: 8 sprites, hires and multicolour, X and Y expansion (Y
//     expansion comes from the timing model: it repeats the data fetch),
//     the multicolour registers, sprite-to-sprite priority (sprite 0 on top),
//     priority against the foreground, both collision registers. A sprite
//     shows over the border. The sprite position, colour and mode registers
//     are read per cycle, the data is latched once per line (cycle 11).
//
// Not modelled: the "late BA" case (a c-access or sprite access whose bus was
// not free reads $FF on the real chip; here it reads the memory), the
// differing behaviour of the old 6569R1 and the grey dots, light pen, pixel
// exact timing of mid-group register writes, the sprite crunch bug, the
// idle-state "display bug" of changing YSCROLL in a line (the model gives the
// chip's own display/idle state, which is used as is), the "FLI" background
// colour on the left border and any NTSC particularity beyond the line
// length.

// VideoBus is the memory the VIC sees.
type VideoBus interface {
	// VICRead returns the byte at a 14-bit address inside the current VIC
	// bank. The machine maps the character ROM at $1000-$1FFF in banks 0 and
	// 2, and the bank bits of $DD00 are already applied.
	VICRead(addr uint16) byte
	// ColorRead returns the colour RAM at a 10-bit index; only the low
	// nibble is used.
	ColorRead(addr uint16) byte
}

// Visible area. The width is 384 pixels (X=-8 to X=375 in the VIC's own
// coordinates: the 320 pixels of the display window and 32 pixels of border
// on each side), the same visible size VICE shows by default for PAL. The
// first column of the picture is processor cycle 13 of a line, the last one
// cycle 60. PAL lines 15 to 286 give 272 rows (36 rows of border above and
// below the 200 rows of the window). For NTSC the width is the same and the
// lines are 31 to 262 (232 rows: 20 rows of border above, 12 below), the
// shorter NTSC frame does not hold more.
const (
	// FrameWidth is the width of Frame in pixels for both variants.
	FrameWidth = 384
	// PALHeight and NTSCHeight are the heights of Frame.
	PALHeight  = 272
	NTSCHeight = 232

	firstVisibleCycle = 13
	lastVisibleCycle  = 60
)

// pepto holds the colours of the C64 palette as Philip "Pepto" Timmermann
// measured them for the PAL VIC-II ("Colodore" is a later, different set),
// published on pepto.de/projects/colorvic. Order is the C64 colour number.
var pepto = [16]color.NRGBA{
	{0x00, 0x00, 0x00, 0xFF}, // 0 black
	{0xFF, 0xFF, 0xFF, 0xFF}, // 1 white
	{0x68, 0x37, 0x2B, 0xFF}, // 2 red
	{0x70, 0xA4, 0xB2, 0xFF}, // 3 cyan
	{0x6F, 0x3D, 0x86, 0xFF}, // 4 purple
	{0x58, 0x8D, 0x43, 0xFF}, // 5 green
	{0x35, 0x28, 0x79, 0xFF}, // 6 blue
	{0xB8, 0xC7, 0x6F, 0xFF}, // 7 yellow
	{0x6F, 0x4F, 0x25, 0xFF}, // 8 orange
	{0x43, 0x39, 0x00, 0xFF}, // 9 brown
	{0x9A, 0x67, 0x59, 0xFF}, // 10 light red
	{0x44, 0x44, 0x44, 0xFF}, // 11 dark grey
	{0x6C, 0x6C, 0x6C, 0xFF}, // 12 grey
	{0x9A, 0xD2, 0x84, 0xFF}, // 13 light green
	{0x6C, 0x5E, 0xB5, 0xFF}, // 14 light blue
	{0x95, 0x95, 0x95, 0xFF}, // 15 light grey
}

// Palette returns the 16 C64 colours (Pepto's PAL values).
func Palette() [16]color.NRGBA { return pepto }

// cell is the decoded 8 pixels of one g-access.
type cell struct {
	col [8]byte // colour of pixel k (0 is the leftmost)
	fg  uint8   // bit k: pixel k is foreground (for priority and collisions)
}

// Renderer draws frames from the cycle states of a Chip. It is not safe for
// concurrent use and does not allocate after NewRenderer.
type Renderer struct {
	t      Timing
	period int // pixels per line (8 per cycle)
	w, h   int
	y0     int // first visible line
	fb     []byte

	// Video matrix line (c-accesses) and the cells of the g-accesses.
	mline, cline [40]byte
	prev, cur    cell

	// Sprites: pointer of the p-access, bytes fetched for the next line
	// (pend), bytes shown in the current line (data) and which sprites show.
	ptr    [8]byte
	pend   [8][3]byte
	data   [8]uint32
	sprOn  uint8
	ss, sb byte // collision bits

	// State for the one pixel border edge of CSEL=0.
	prevBorder bool
	lastGfx    byte // colour of the last pixel of the previous cycle without the border
	lastSpr    bool // that pixel is covered by a sprite
}

// NewRenderer returns a renderer for a chip variant.
func NewRenderer(v Variant) *Renderer {
	t := TimingFor(v)
	r := &Renderer{t: t, period: t.Cycles * 8, w: FrameWidth}
	if v == NTSC {
		r.h, r.y0 = NTSCHeight, 31
	} else {
		r.h, r.y0 = PALHeight, 15
	}
	r.fb = make([]byte, r.w*r.h)
	return r
}

// Size returns the size of Frame in pixels: 384x272 for PAL, 384x232 for NTSC.
func (r *Renderer) Size() (w, h int) { return r.w, r.h }

// Frame returns the picture as palette indices (0 to 15), Size width times
// height, row-major. It is valid after the last cycle of a frame; the slice
// is reused (the renderer draws into it), copy it to keep a frame.
func (r *Renderer) Frame() []byte { return r.fb }

// Collisions returns the collision bits set since the last call and clears
// them: bit n is sprite n. The first value is the sprite-sprite register
// ($D01E), the second the sprite-background register ($D01F). The machine
// raises the IRQ flags (bits 1 and 2 of $D019) when a register goes from
// zero to non-zero.
func (r *Renderer) Collisions() (spriteSprite, spriteBackground byte) {
	ss, sb := r.ss, r.sb
	r.ss, r.sb = 0, 0
	return ss, sb
}

// PendingCollisions reports the collision bits without clearing them.
func (r *Renderer) PendingCollisions() (spriteSprite, spriteBackground byte) { return r.ss, r.sb }

// Reset clears the picture and the internal state.
func (r *Renderer) Reset() {
	clear(r.fb)
	*r = Renderer{t: r.t, period: r.period, w: r.w, h: r.h, y0: r.y0, fb: r.fb}
}

// Step draws one cycle. c is the state Chip.Tick returned for it, regs the
// register file as the VIC sees it (Chip.Reg values; the renderer only reads
// $00-$2E), bus the memory. It must be called once for every cycle, in order.
func (r *Renderer) Step(c Cycle, regs *[0x40]byte, bus VideoBus) {
	x := int(c.X)
	vm := uint16(regs[0x18]&0xF0) << 6

	if x == 11 {
		// Latch the sprite data of this line: the sprites 0 to 2 were
		// fetched at the end of the previous line, 3 to 7 are done now.
		for n := 0; n < 8; n++ {
			p := &r.pend[n]
			r.data[n] = uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
		}
		r.sprOn = c.Display
	}

	// Sprite pointers and data.
	if c.Ph1.Kind == AccP {
		if n := c.Ph1.Sprite; c.DMA>>n&1 != 0 {
			r.ptr[n] = bus.VICRead(vm | 0x3F8 | uint16(n))
		}
	} else if c.Ph1.Kind == AccS {
		r.fetch(c.Ph1.Sprite, c.MC1, bus)
	}
	if c.Ph2.Kind == AccS {
		r.fetch(c.Ph2.Sprite, c.MC2, bus)
	}
	// c-access.
	if c.Ph2.Kind == AccC {
		if i := x - 15; i >= 0 && i < 40 {
			r.mline[i] = bus.VICRead(vm | c.VC&0x3FF)
			r.cline[i] = bus.ColorRead(c.VC&0x3FF) & 15
		}
	}

	row := int(c.Line) - r.y0
	visible := row >= 0 && row < r.h && x >= firstVisibleCycle && x <= lastVisibleCycle
	if visible || r.sprOn != 0 {
		r.emit(&c, regs, row, visible)
	}
	r.prevBorder = c.Flags&(FlagMainBorder|FlagVBorder) != 0

	// g-access: decode the cell shown from the next cycle on.
	r.prev = r.cur
	if c.Ph1.Kind == AccG && x >= 16 && x <= 55 {
		r.decode(&c, regs, bus)
	} else {
		bg := regs[0x21] & 15
		r.cur = cell{col: [8]byte{bg, bg, bg, bg, bg, bg, bg, bg}}
	}
}

// fetch reads one sprite data byte.
func (r *Renderer) fetch(n, mc uint8, bus VideoBus) {
	mc &= 63
	r.pend[n&7][mc%3] = bus.VICRead(uint16(r.ptr[n&7])<<6 | uint16(mc))
}

// decode turns the g-access of cycle c into a cell.
func (r *Renderer) decode(c *Cycle, regs *[0x40]byte, bus VideoBus) {
	display := c.Flags&FlagDisplay != 0
	ctrl1, ctrl2 := regs[0x11], regs[0x16]
	ecm, bmm, mcm := ctrl1&0x40 != 0, ctrl1&0x20 != 0, ctrl2&0x10 != 0
	var m, cl byte // video matrix byte and colour nibble (0 in idle state)
	var addr uint16
	if display {
		i := int(c.X) - 16
		m, cl = r.mline[i], r.cline[i]
		rc := uint16(c.RC & 7)
		if bmm {
			vc := (c.VC - 1) & 0x3FF
			addr = uint16(regs[0x18]&8)<<10 | vc<<3 | rc
			if ecm {
				addr &^= 0x600
			}
		} else {
			ch := uint16(m)
			if ecm {
				ch &= 0x3F
			}
			addr = uint16(regs[0x18]&0x0E)<<10 | ch<<3 | rc
		}
	} else if ecm {
		addr = 0x39FF
	} else {
		addr = 0x3FFF
	}
	g := bus.VICRead(addr & 0x3FFF)

	bg0 := regs[0x21] & 15
	cc := &r.cur
	cc.fg = 0
	switch {
	case ecm && (bmm || mcm):
		// Invalid modes: black. The foreground follows the mode the bits
		// select without ECM (hires bits, or pairs when MCM is set and, for
		// text, the colour bit 3 is set).
		cc.col = [8]byte{}
		if mcm && (bmm || cl&8 != 0) {
			cc.fg = mcFG[g]
		} else {
			cc.fg = rev8[g]
		}
	case !bmm && !mcm:
		fgc := cl
		bgc := bg0
		if ecm {
			bgc = regs[0x21+m>>6] & 15
		}
		for k := 0; k < 8; k++ {
			if g>>(7-k)&1 != 0 {
				cc.col[k] = fgc
			} else {
				cc.col[k] = bgc
			}
		}
		cc.fg = rev8[g]
	case !bmm && mcm:
		if cl&8 == 0 {
			for k := 0; k < 8; k++ {
				if g>>(7-k)&1 != 0 {
					cc.col[k] = cl
				} else {
					cc.col[k] = bg0
				}
			}
			cc.fg = rev8[g]
			break
		}
		cols := [4]byte{bg0, regs[0x22] & 15, regs[0x23] & 15, cl & 7}
		for k := 0; k < 4; k++ {
			v := cols[g>>(6-2*k)&3]
			cc.col[2*k], cc.col[2*k+1] = v, v
		}
		cc.fg = mcFG[g]
	case bmm && !mcm:
		hi, lo := m>>4, m&15
		for k := 0; k < 8; k++ {
			if g>>(7-k)&1 != 0 {
				cc.col[k] = hi
			} else {
				cc.col[k] = lo
			}
		}
		cc.fg = rev8[g]
	default: // multicolour bitmap
		cols := [4]byte{bg0, m >> 4, m & 15, cl}
		for k := 0; k < 4; k++ {
			v := cols[g>>(6-2*k)&3]
			cc.col[2*k], cc.col[2*k+1] = v, v
		}
		cc.fg = mcFG[g]
	}
}

// rev8[g] is g with the bit order reversed (bit k = pixel k); mcFG[g] has bit
// k set when the pixel pair of pixel k is 10 or 11, the multicolour
// foreground.
var rev8, mcFG [256]uint8

func init() {
	for g := 0; g < 256; g++ {
		var rv, mf uint8
		for k := 0; k < 8; k++ {
			if g>>(7-k)&1 != 0 {
				rv |= 1 << k
			}
			if g>>(7-(k&^1))&1 != 0 {
				mf |= 1 << k
			}
		}
		rev8[g], mcFG[g] = rv, mf
	}
}

// emit produces the 8 pixels of a cycle: graphics, border, sprites. It
// updates the collision bits and, when visible, the frame.
func (r *Renderer) emit(c *Cycle, regs *[0x40]byte, row int, visible bool) {
	x := int(c.X)
	xs := int(regs[0x16] & 7)
	border := c.Flags&(FlagMainBorder|FlagVBorder) != 0
	bcol := regs[0x20] & 15

	var out [8]byte
	var fgReal, fgPrio uint8
	var gfx7 byte // colour of pixel 7 without the border
	for i := 0; i < 8; i++ {
		var col byte
		var fg uint8
		if j := i - xs; j < 0 {
			col, fg = r.prev.col[8+j], r.prev.fg>>(8+j)&1
		} else {
			col, fg = r.cur.col[j], r.cur.fg>>j&1
		}
		fgReal |= fg << i
		if i == 7 {
			gfx7 = col
		}
		if border {
			out[i] = bcol
		} else {
			out[i] = col
			fgPrio |= fg << i
		}
	}
	// The CSEL=0 edges are one pixel inside a cycle edge of the flip-flops
	// (X=31 and X=335, the comparators switch at the next cycle).
	patch := -1
	var patchCol byte
	if regs[0x16]&8 == 0 && visible && x > firstVisibleCycle {
		if r.prevBorder && !border && x == r.t.LeftCSEL0 && !r.lastSpr {
			patch, patchCol = 7, r.lastGfx
		} else if !r.prevBorder && border && x == r.t.RightCSEL0 && !r.lastSpr {
			patch, patchCol = 7, bcol
		}
	}

	// Sprites.
	var sprPix uint8
	if r.sprOn != 0 {
		sprPix = r.sprites(x, regs, &out, fgReal, fgPrio)
	}

	r.lastGfx = gfx7
	r.lastSpr = sprPix&0x80 != 0
	if !visible {
		return
	}
	base := row*r.w + (x-firstVisibleCycle)*8
	if patch >= 0 {
		r.fb[base-1] = patchCol
	}
	copy(r.fb[base:base+8], out[:])
}

// sprites draws the sprites of one cycle into out and returns a mask of the
// pixels a sprite covers (bit 7 is set when pixel 7 is covered).
func (r *Renderer) sprites(x int, regs *[0x40]byte, out *[8]byte, fgReal, fgPrio uint8) uint8 {
	period := r.period
	x0 := (x-17)*8 + 24 // X of the first pixel of the cycle
	if x0 < 0 {
		x0 += period
	}
	var smask, win [8]uint8
	var wcol [8]byte
	for i := range win {
		win[i] = 0xFF
	}
	some := false
	for n := 0; n < 8; n++ {
		if r.sprOn>>n&1 == 0 {
			continue
		}
		sx := int(regs[2*n]) | int(regs[0x10]>>n&1)<<8
		if sx >= period {
			continue
		}
		xe := uint(regs[0x1D] >> n & 1)
		width := 24 << xe
		d0 := x0 - sx
		if d0 < 0 {
			d0 += period
		}
		if d0 >= width && d0 < period-7 {
			continue
		}
		data := r.data[n]
		mc := regs[0x1C]>>n&1 != 0
		own := regs[0x27+n] & 15
		for pi := 0; pi < 8; pi++ {
			d := d0 + pi
			if d >= period {
				d -= period
			}
			if d >= width {
				continue
			}
			p := uint(d) >> xe
			col := own
			if mc {
				switch data >> (22 - p&^1) & 3 {
				case 0:
					continue
				case 1:
					col = regs[0x25] & 15
				case 3:
					col = regs[0x26] & 15
				}
			} else if data>>(23-p)&1 == 0 {
				continue
			}
			smask[pi] |= 1 << n
			if win[pi] == 0xFF {
				win[pi], wcol[pi] = uint8(n), col
			}
			some = true
		}
	}
	if !some {
		return 0
	}
	var covered uint8
	prio := regs[0x1B]
	for pi := 0; pi < 8; pi++ {
		m := smask[pi]
		if m == 0 {
			continue
		}
		if m&(m-1) != 0 {
			r.ss |= m
		}
		if fgReal>>pi&1 != 0 {
			r.sb |= m
		}
		if prio>>win[pi]&1 != 0 && fgPrio>>pi&1 != 0 {
			continue
		}
		out[pi] = wcol[pi]
		covered |= 1 << pi
	}
	return covered
}
