// Package vicii is a bus timing model of the VIC-II (6569 PAL and 6567R8
// NTSC) for the Frame X-ray: for every cycle of a frame it says who owns the
// bus, whether the CPU is held (BA, AEC), which access the VIC makes, the
// raster interrupt, the display and idle state, the sprite DMA and the two
// border flip-flops. It is driven by the VIC registers, which the machine
// (machine.go) changes at the cycle a program writes them.
//
// Nothing is drawn: there are no pixels, no collisions and no light pen. The
// model follows Christian Bauer, "The MOS 6567/6569 video controller (VIC-II)
// and its application in the Commodore 64" (2024-09-29 edition, section
// numbers below), plus the cycle numbers that docs/vicxray.md derives from it
// and the few places where real VICE (x64sc) had to settle a question. The
// design, the sources and the list of what is not modelled are in
// docs/vicxray.md.
package vicii

// Variant is a VIC-II chip.
type Variant uint8

const (
	// PAL is the 6569: 63 cycles on 312 lines.
	PAL Variant = iota
	// NTSC is the 6567R8: 65 cycles on 263 lines.
	NTSC
)

func (v Variant) String() string {
	if v == NTSC {
		return "NTSC 6567R8"
	}
	return "PAL 6569"
}

// Timing is the geometry and the fixed cycle numbers of a chip. Cycle numbers
// are 1-based within a line, as in Bauer's article.
type Timing struct {
	Variant Variant
	Lines   int // raster lines per frame
	Cycles  int // cycles per line
	// ClockHz is the processor clock of the machine.
	ClockHz int
	// SpriteP0 is the cycle of the p-access of sprite 0. Sprite n is
	// fetched in the cycles SpriteP0+2n and SpriteP0+2n+1 (modulo the line:
	// the sprites 3 to 7 fall into the first ten cycles of the next line).
	SpriteP0 int
	// The border comparators (see docs/vicxray.md, "The border"): the cycle
	// in which the main border flip-flop is set on the right for CSEL=0 and
	// CSEL=1, and reset on the left for CSEL=1 and CSEL=0.
	RightCSEL0, RightCSEL1 int
	LeftCSEL1, LeftCSEL0   int
	// VCompare is the cycle in which the vertical comparators are looked at
	// (the last cycle of the line).
	VCompare int
	// NewSpriteCycle is the cycle of the data counter load and display
	// decision of the sprites (Bauer 3.8.1 rule 4).
	NewSpriteCycle int
}

// TimingFor returns the timing of a chip.
func TimingFor(v Variant) Timing {
	if v == NTSC {
		return Timing{
			Variant: NTSC, Lines: 263, Cycles: 65, ClockHz: 1022727,
			SpriteP0: 59, RightCSEL0: 56, RightCSEL1: 57, LeftCSEL1: 17, LeftCSEL0: 18,
			VCompare: 65, NewSpriteCycle: 58,
		}
	}
	return Timing{
		Variant: PAL, Lines: 312, Cycles: 63, ClockHz: 985248,
		SpriteP0: 58, RightCSEL0: 56, RightCSEL1: 57, LeftCSEL1: 17, LeftCSEL0: 18,
		VCompare: 63, NewSpriteCycle: 58,
	}
}

// CyclesPerFrame is the length of a frame.
func (t Timing) CyclesPerFrame() int { return t.Lines * t.Cycles }

// AccessKind is a VIC memory access (Bauer 3.6.2) or the lack of one.
type AccessKind uint8

const (
	// AccNone: the VIC makes no access in this phase (the slot of phase 2
	// that belongs to the CPU).
	AccNone AccessKind = iota
	// AccIdle: an idle access to $3fff.
	AccIdle
	// AccRefresh: a DRAM refresh read.
	AccRefresh
	// AccG: a g-access (character generator or bitmap; in idle state the
	// access to $3fff).
	AccG
	// AccC: a c-access (video matrix and colour RAM), phase 2 only.
	AccC
	// AccP: the pointer fetch of a sprite, phase 1 only.
	AccP
	// AccS: a sprite data access.
	AccS
	// AccHold: AEC is low but the VIC makes no access of its own (the bus is
	// held between two blocks of accesses).
	AccHold
)

var accessNames = [...]string{"none", "idle", "refresh", "g", "c", "p", "s", "hold"}

func (k AccessKind) String() string {
	if int(k) < len(accessNames) {
		return accessNames[k]
	}
	return "?"
}

// Access is one VIC access: a kind and, for sprite accesses, the sprite.
type Access struct {
	Kind   AccessKind
	Sprite uint8
}

// Cycle flags.
const (
	// FlagBadline: a bad line condition holds in this cycle.
	FlagBadline uint16 = 1 << iota
	// FlagDisplay: the display logic is in display state (else idle state).
	FlagDisplay
	// FlagMainBorder and FlagVBorder: the border flip-flops are set.
	FlagMainBorder
	FlagVBorder
	// FlagIRQ: the VIC's IRQ line is active.
	FlagIRQ
	// FlagRasterIRQ: the raster compare set its interrupt flag in this cycle.
	FlagRasterIRQ
	// FlagCStart: the first valid c-access of a bad line (BA had been low
	// for three cycles before it).
	FlagCStart
	// FlagLateBA: a c-access or a sprite access was due, but AEC was still
	// high because BA had not been low for three cycles (Bauer 3.14.6): the
	// VIC read $ff instead of the data.
	FlagLateBA
)

// Cycle is the state of the VIC in one cycle.
type Cycle struct {
	Line uint16 // raster line the cycle belongs to (not the RASTER register)
	X    uint8  // cycle number in the line, 1-based
	// Ph1 is the VIC's access in the first clock phase, Ph2 its access in
	// the second phase (AccNone when the CPU's slot is free).
	Ph1, Ph2 Access
	// BA is the level of the BA line: false means low, the VIC asks for the
	// bus and the CPU stops at its next read. AEC low means the VIC owns the
	// bus in phase 2.
	BALow  bool
	AECLow bool
	Flags  uint16
	// DMA is the set of sprites with DMA on (bit n: sprite n), Display the
	// set of sprites whose display is on.
	DMA, Display uint8
	// VC, VCBase and RC are the display counters; Raster is the RASTER
	// register as seen in this cycle.
	VC, VCBase uint16
	RC         uint8
	Raster     uint16
	// MC1 and MC2 are the sprite data counter (MC) values the s-access of
	// phase 1 and of phase 2 uses (before the counter advances); the sprite is
	// Ph1.Sprite or Ph2.Sprite. They are only set when that phase is an
	// s-access (or, for MC2, a sprite access whose AEC came too late).
	MC1, MC2 uint8
}

// Has reports whether a flag is set.
func (c *Cycle) Has(f uint16) bool { return c.Flags&f != 0 }

// Register numbers used by the model.
const (
	RegCtrl1   = 0x11 // $D011: YSCROLL, RSEL, DEN, BMM, ECM, RASTER bit 8
	RegRaster  = 0x12 // $D012
	RegSprEn   = 0x15 // $D015
	RegCtrl2   = 0x16 // $D016: XSCROLL, CSEL, MCM
	RegSprYExp = 0x17 // $D017
	RegIRQFlag = 0x19 // $D019
	RegIRQMask = 0x1A // $D01A
)

// Chip is the VIC-II timing state. It is not safe for concurrent use.
type Chip struct {
	t   Timing
	reg [0x40]byte

	// Position of the current cycle.
	line, x int
	frame   int
	raster  int // the RASTER counter
	fired   bool

	flags    byte // $D019 latch, bits 0 to 3
	rasterEv bool

	denLatch bool
	display  bool
	vc, vcb  int
	vmli     int
	rc       int

	mainFF, vFF bool

	// Sprites.
	dma, disp    uint8
	flip         uint8
	mcBase, mc   [8]int
	baRun        int     // consecutive earlier cycles with BA low
	spriteWin    []uint8 // per cycle: sprites whose BA window covers it
	spriteP      []int8  // per cycle: sprite whose p-access is there, or -1
	spriteSecond []int8  // per cycle: sprite whose second cycle it is
}

// NewChip returns a chip in the state after power on, positioned before the first
// cycle of line 0.
func NewChip(v Variant) *Chip {
	c := &Chip{t: TimingFor(v)}
	c.buildTables()
	c.Reset()
	return c
}

// Timing returns the chip's timing.
func (c *Chip) Timing() Timing { return c.t }

func (c *Chip) buildTables() {
	L := c.t.Cycles
	c.spriteWin = make([]uint8, L+1)
	c.spriteP = make([]int8, L+1)
	c.spriteSecond = make([]int8, L+1)
	for i := range c.spriteP {
		c.spriteP[i], c.spriteSecond[i] = -1, -1
	}
	wrap := func(x int) int { return (x-1+2*L)%L + 1 }
	for n := 0; n < 8; n++ {
		p := wrap(c.t.SpriteP0 + 2*n)
		c.spriteP[p] = int8(n)
		c.spriteSecond[wrap(p+1)] = int8(n)
		// BA is low from three cycles before the first s-access to the
		// last one (Bauer 2.4.3, 3.8.1).
		for d := -3; d <= 1; d++ {
			c.spriteWin[wrap(p+d)] |= 1 << n
		}
	}
}

// Reset puts the registers and the counters in the power-on state. The next
// Tick is cycle 1 of line 0.
func (c *Chip) Reset() {
	*c = Chip{t: c.t, spriteWin: c.spriteWin, spriteP: c.spriteP, spriteSecond: c.spriteSecond}
	c.line, c.x = c.t.Lines-1, c.t.Cycles
	c.raster = c.t.Lines - 1
	c.frame = -1
	c.mainFF, c.vFF = true, true
}

// Frame returns the number of the current frame (0 from the first cycle).
func (c *Chip) Frame() int { return c.frame }

// Position returns the line and the cycle (1-based) of the current cycle.
func (c *Chip) Position() (line, x int) { return c.line, c.x }

// Raster returns the RASTER counter.
func (c *Chip) Raster() int { return c.raster }

// rasterCompare is the 9 bit compare value.
func (c *Chip) rasterCompare() int {
	return int(c.reg[RegRaster]) | int(c.reg[RegCtrl1]&0x80)<<1
}

func (c *Chip) yscroll() int { return int(c.reg[RegCtrl1] & 7) }
func (c *Chip) den() bool    { return c.reg[RegCtrl1]&0x10 != 0 }
func (c *Chip) rsel() bool   { return c.reg[RegCtrl1]&0x08 != 0 }
func (c *Chip) csel() bool   { return c.reg[RegCtrl2]&0x08 != 0 }

func (c *Chip) setRaster(r int) {
	c.raster = r
	c.fired = false
	if r == 0 {
		// Outside of $30-$f7 VCBASE is reset; the line is the one in which
		// the register wraps (Bauer 3.7.2 rule 1).
		c.vcb = 0
		c.denLatch = false
	}
}

// badline is the bad line condition (Bauer 3.5).
func (c *Chip) badline() bool {
	return c.raster >= 0x30 && c.raster <= 0xF7 && c.raster&7 == c.yscroll() && c.denLatch
}

// Tick moves to the next cycle and returns the state of the VIC in it. The
// state is the one after the events of the first clock phase; the CPU's
// access of the second phase comes after it and a register write of it takes
// effect from the next Tick.
func (c *Chip) Tick() Cycle {
	L := c.t.Cycles
	c.x++
	if c.x > L {
		c.x = 1
		c.line++
		if c.line >= c.t.Lines {
			c.line = 0
			c.frame++
		}
	}
	x := c.x
	c.rasterEv = false

	// The RASTER register changes in cycle 1, in line 0 one cycle later.
	if (x == 1 && c.line != 0) || (x == 2 && c.line == 0) {
		c.setRaster(c.line)
	}

	// Raster compare (Bauer 3.12): once per RASTER value, and when a
	// register write makes the compare match in the middle of a line.
	if !c.fired && c.raster == c.rasterCompare() {
		c.fired = true
		c.flags |= 1
		c.rasterEv = true
	}

	if c.raster == 0x30 && c.den() {
		c.denLatch = true
	}
	bad := c.badline()
	if bad {
		c.display = true
	}
	if x == 14 {
		c.vc = c.vcb
		c.vmli = 0
		if bad {
			c.rc = 0
		}
	}

	// Sprite advance flip-flops and DMA (Bauer 3.8.1).
	yexp := c.reg[RegSprYExp]
	c.flip |= ^yexp
	switch {
	case x == 16:
		for n := 0; n < 8; n++ {
			if c.flip>>n&1 != 0 {
				c.mcBase[n] = c.mc[n]
				if c.mcBase[n] == 63 {
					c.dma &^= 1 << n
				}
			}
		}
	case x == 55 || x == 56:
		c.spriteCheck()
	case x == 57:
		for n := 0; n < 8; n++ {
			if yexp>>n&1 != 0 && c.dma>>n&1 != 0 {
				c.flip ^= 1 << n
			}
		}
	case x == c.t.NewSpriteCycle:
		for n := 0; n < 8; n++ {
			c.mc[n] = c.mcBase[n]
			if c.dma>>n&1 != 0 && c.reg[2*n+1] == byte(c.raster) {
				c.disp |= 1 << n
			} else if c.dma>>n&1 == 0 {
				c.disp &^= 1 << n
			}
		}
	}

	// Display state ends in cycle 58 when RC is 7 (Bauer 3.7.1, 3.7.2).
	if x == 58 {
		if c.rc == 7 && !bad {
			c.display = false
			c.vcb = c.vc
		}
		if c.display {
			c.rc = (c.rc + 1) & 7
		}
	}

	// BA: bad line (cycles 12 to 54) and the sprite windows.
	ba := bad && x >= 12 && x <= 54
	if c.spriteWin[x]&c.dma != 0 {
		ba = true
	}
	aec := ba && c.baRun >= 3
	if ba {
		c.baRun++
	} else {
		c.baRun = 0
	}

	cy := Cycle{Line: uint16(c.line), X: uint8(x), BALow: ba, AECLow: aec}

	// Phase 1 access.
	switch {
	case c.spriteP[x] >= 0:
		cy.Ph1 = Access{AccP, uint8(c.spriteP[x])}
	case c.spriteSecond[x] >= 0 && c.dma>>uint(c.spriteSecond[x])&1 != 0:
		cy.Ph1 = Access{AccS, uint8(c.spriteSecond[x])}
		cy.MC1 = uint8(c.mc[c.spriteSecond[x]])
		c.mc[c.spriteSecond[x]]++
	case x >= 11 && x <= 15:
		cy.Ph1 = Access{Kind: AccRefresh}
	case x >= 16 && x <= 55:
		cy.Ph1 = Access{Kind: AccG}
		if c.display {
			c.vc = (c.vc + 1) & 0x3FF
			c.vmli++
		}
	default:
		cy.Ph1 = Access{Kind: AccIdle}
	}

	// Phase 2: c-accesses in a bad line, sprite data in the sprite cycles.
	switch {
	case c.spriteP[x] >= 0 && c.dma>>uint(c.spriteP[x])&1 != 0:
		n := uint8(c.spriteP[x])
		cy.MC2 = uint8(c.mc[n])
		if aec {
			cy.Ph2 = Access{AccS, n}
		} else {
			cy.Flags |= FlagLateBA
		}
		c.mc[n]++
	case c.spriteSecond[x] >= 0 && c.dma>>uint(c.spriteSecond[x])&1 != 0:
		n := uint8(c.spriteSecond[x])
		cy.MC2 = uint8(c.mc[n])
		if aec {
			cy.Ph2 = Access{AccS, n}
		} else {
			cy.Flags |= FlagLateBA
		}
		c.mc[n]++
	case bad && x >= 15 && x <= 54 && ba:
		if aec {
			cy.Ph2 = Access{Kind: AccC}
			if c.baRun == 4 {
				cy.Flags |= FlagCStart
			}
		} else {
			cy.Flags |= FlagLateBA
		}
	case aec:
		cy.Ph2 = Access{Kind: AccHold}
	}

	c.borders(x)

	if bad {
		cy.Flags |= FlagBadline
	}
	if c.display {
		cy.Flags |= FlagDisplay
	}
	if c.mainFF {
		cy.Flags |= FlagMainBorder
	}
	if c.vFF {
		cy.Flags |= FlagVBorder
	}
	if c.flags&c.reg[RegIRQMask]&0x0F != 0 {
		cy.Flags |= FlagIRQ
	}
	if c.rasterEv {
		cy.Flags |= FlagRasterIRQ
	}
	cy.DMA, cy.Display = c.dma, c.disp
	cy.VC, cy.VCBase, cy.RC, cy.Raster = uint16(c.vc), uint16(c.vcb), uint8(c.rc), uint16(c.raster)
	return cy
}

// spriteCheck is the DMA check of cycles 55 and 56.
func (c *Chip) spriteCheck() {
	for n := 0; n < 8; n++ {
		if c.reg[RegSprEn]>>n&1 != 0 && c.reg[2*n+1] == byte(c.raster) && c.dma>>n&1 == 0 {
			c.dma |= 1 << n
			c.mcBase[n] = 0
			c.flip |= 1 << n
		}
	}
}

// borders runs the comparators of the border flip-flops (Bauer 3.9). The
// registers are the ones of the end of the previous cycle.
func (c *Chip) borders(x int) {
	top, bottom := 55, 247
	if c.rsel() {
		top, bottom = 51, 251
	}
	if x == c.t.VCompare {
		if c.raster == bottom {
			c.vFF = true
		}
		if c.raster == top && c.den() {
			c.vFF = false
		}
	}
	csel := c.csel()
	if (!csel && x == c.t.RightCSEL0) || (csel && x == c.t.RightCSEL1) {
		c.mainFF = true
	}
	if (csel && x == c.t.LeftCSEL1) || (!csel && x == c.t.LeftCSEL0) {
		if c.raster == bottom {
			c.vFF = true
		} else if c.raster == top && c.den() {
			c.vFF = false
		}
		if !c.vFF {
			c.mainFF = false
		}
	}
}

// Read returns a register as the CPU reads it in the current cycle.
func (c *Chip) Read(r int) byte {
	r &= 0x3F
	switch {
	case r == RegCtrl1:
		return c.reg[r]&0x7F | byte(c.raster>>1)&0x80
	case r == RegRaster:
		return byte(c.raster)
	case r == RegIRQFlag:
		v := c.flags&0x0F | 0x70
		if c.flags&c.reg[RegIRQMask]&0x0F != 0 {
			v |= 0x80
		}
		return v
	case r == RegIRQMask:
		return c.reg[r] | 0xF0
	case r == 0x13 || r == 0x14 || r == 0x1E || r == 0x1F:
		return 0
	case r == RegCtrl2:
		return c.reg[r] | 0xC0
	case r == 0x18:
		return c.reg[r] | 0x01
	case r >= 0x2F:
		return 0xFF
	case r >= 0x20:
		return c.reg[r] | 0xF0
	}
	return c.reg[r]
}

// Write stores a register in the second phase of the current cycle; the chip
// sees it from the next Tick.
func (c *Chip) Write(r int, v byte) {
	r &= 0x3F
	switch r {
	case RegIRQFlag:
		c.flags &^= v & 0x0F
		return
	case RegIRQMask:
		c.reg[r] = v & 0x0F
		return
	case 0x13, 0x14, 0x1E, 0x1F:
		return
	}
	if r < 0x2F {
		c.reg[r] = v
	}
}

// IRQ reports whether the IRQ line is active now.
func (c *Chip) IRQ() bool { return c.flags&c.reg[RegIRQMask]&0x0F != 0 }

// Reg returns the register file as written (no read side effects).
func (c *Chip) Reg(r int) byte { return c.reg[r&0x3F] }

// Regs returns the register file itself (not a copy), the form Renderer.Step
// takes. The renderer only reads it; write through Write.
func (c *Chip) Regs() *[0x40]byte { return &c.reg }

// SetPower sets the registers a booted C64 has (the KERNAL's init): screen on,
// 25 lines, 40 columns, the usual memory pointers and colours.
func (c *Chip) SetPower() {
	c.reg[RegCtrl1] = 0x1B
	c.reg[RegCtrl2] = 0xC8
	c.reg[0x18] = 0x14
	c.reg[0x20] = 0x0E
	c.reg[0x21] = 0x06
}
