// Package vicline records what the VIC-II is told on every raster line of one
// frame: the program is run for one frame with a stopping store checkpoint on
// the VIC registers, and each write is placed on the raster line and the
// cycle it happened. From the writes the package rebuilds the register image
// of every line (colours, scroll and mode registers, sprites), the bad lines
// and the lines where a raster interrupt was set up.
//
// The package knows nothing about VICE: [Run] talks to a [Driver], which the
// debugger implements and the tests fake.
package vicline

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Limits of a capture.
const (
	// RegCount is the number of VIC-II registers ($D000-$D02E).
	RegCount = 0x2F
	// DefaultMaxEvents is the most register writes one capture records
	// unless Options.MaxEvents says otherwise; HardMaxEvents is the most it
	// may be set to. Each write costs one stop of the emulator.
	DefaultMaxEvents = 2000
	HardMaxEvents    = 20000
	// DefaultTimeout bounds the capture; what was recorded by then is kept.
	DefaultTimeout = 20 * time.Second
	// MaxLines bounds the rows of a capture (PAL has 312 lines).
	MaxLines = 320
)

// The registers the view cares for.
const (
	RegCtrl1   = 0x11 // $D011
	RegRaster  = 0x12 // $D012
	RegSprEn   = 0x15 // $D015
	RegCtrl2   = 0x16 // $D016
	RegSprYExp = 0x17 // $D017
	RegMem     = 0x18 // $D018
	RegIRQMask = 0x1A // $D01A
	RegSprXExp = 0x1D // $D01D
	RegBorder  = 0x20 // $D020
	RegBg0     = 0x21 // $D021
)

// ErrNoVIC is returned for a machine that has no VIC-II.
var ErrNoVIC = errors.New("vicline: this machine has no VIC-II")

// Timing is the geometry of the frame.
type Timing struct {
	Lines         int // raster lines per frame
	CyclesPerLine int
}

// Options of a capture.
type Options struct {
	Timing    Timing
	MaxEvents int           // 0: DefaultMaxEvents
	Timeout   time.Duration // 0: DefaultTimeout
}

// Write is one store to a VIC-II register.
type Write struct {
	Line, Cycle int
	Reg         uint8 // 0 to RegCount-1
	Value       uint8
	PC          uint16 // address of the instruction that stored
	// The source of PC, filled in by the caller when known.
	File    string
	SrcLine int
	Label   string
	HasSrc  bool
}

// Row is one raster line.
type Row struct {
	// Regs is the register image at the end of the line, after its writes.
	Regs [RegCount]byte
	// Writes are the stores on the line, in time order (a view into
	// Capture.Writes).
	Writes []Write
	// Bad: the VIC-II reads the character pointers on this line and steals
	// the cycles of the CPU.
	Bad bool
	// IRQ: the raster interrupt was set for this line by a write in the frame.
	IRQ bool
}

// Capture is the result: one frame.
type Capture struct {
	Timing  Timing
	Initial [RegCount]byte // the registers when the frame started
	Rows    []Row
	Writes  []Write
	// Truncated: the capture stopped before the frame ended (too many
	// writes, or out of time); the rows after the last write are as they
	// were then.
	Truncated bool
	// Stops and Elapsed are the cost of the capture.
	Stops   int
	Elapsed time.Duration
}

// HitKind says why the program stopped.
type HitKind int

const (
	// HitWrite: a store to the VIC range.
	HitWrite HitKind = iota
	// HitFrame: the next frame began.
	HitFrame
)

// Hit is one stop of the program during a capture.
type Hit struct {
	Kind        HitKind
	Line, Cycle int
	// For a write: the instruction (PC), the address it stored to when known
	// (HasAccess), the CPU registers and the 6510 port ($01).
	PC        uint16
	Addr      uint16
	HasAccess bool
	A, X, Y   uint8
	Port1     uint8
}

// Driver is the machine under capture.
type Driver interface {
	// Begin prepares the capture: stops the program and sets the store
	// checkpoint over $D000-$D3FF. End undoes it and lets the program go on
	// if it was running; it is always called after a successful Begin.
	Begin(ctx context.Context) error
	End()
	// FrameStart runs to the first instruction of raster line 0.
	FrameStart(ctx context.Context) error
	// Read reads memory as the CPU sees it, while the program is stopped.
	Read(ctx context.Context, addr uint16, n int) ([]byte, error)
	// Next runs until the next write to the VIC range or the start of the
	// next frame.
	Next(ctx context.Context) (Hit, error)
}

// Run captures one frame.
func Run(ctx context.Context, drv Driver, opt Options) (*Capture, error) {
	tm := opt.Timing
	if tm.Lines <= 0 || tm.Lines > MaxLines || tm.CyclesPerLine <= 0 {
		return nil, fmt.Errorf("vicline: bad frame geometry %dx%d", tm.Lines, tm.CyclesPerLine)
	}
	maxEv := opt.MaxEvents
	if maxEv <= 0 {
		maxEv = DefaultMaxEvents
	}
	maxEv = min(maxEv, HardMaxEvents)
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	start := time.Now()
	if err := drv.Begin(ctx); err != nil {
		return nil, err
	}
	defer drv.End()
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Getting to the start of the frame is not limited by the capture's time:
	// without it there is nothing to show.
	if err := drv.FrameStart(ctx); err != nil {
		return nil, err
	}
	b, err := drv.Read(ctx, 0xD000, RegCount)
	if err != nil {
		return nil, err
	}
	if len(b) != RegCount {
		return nil, fmt.Errorf("vicline: read %d registers, wanted %d", len(b), RegCount)
	}
	c := &Capture{Timing: tm}
	copy(c.Initial[:], b)
	c.Initial[RegCtrl1] &^= 0x80 // bit 7 reads as the raster line
	cur := c.Initial

	prev := -1
	stops := 0
	// out reports whether the capture ends here: the caller's context ending
	// is an error, running out of capture time is not.
	timedOut := func(err error) bool { return cctx.Err() != nil && ctx.Err() == nil && err != nil }
loop:
	for {
		if len(c.Writes) >= maxEv {
			c.Truncated = true
			break
		}
		h, err := drv.Next(cctx)
		stops++
		if err != nil {
			if timedOut(err) {
				c.Truncated = true
				break
			}
			return nil, err
		}
		if h.Kind == HitFrame {
			break
		}
		key := h.Line*256 + h.Cycle
		if key < prev {
			break // the beam is in the next frame
		}
		prev = key
		if h.Line < 0 || h.Line >= tm.Lines || !ioVisible(h.Port1) {
			continue // not a line of the frame, or the store went to the RAM under the I/O area
		}
		w, ok, err := writeOf(cctx, drv, h, &cur)
		if err != nil {
			if timedOut(err) {
				c.Truncated = true
				break loop
			}
			return nil, err
		}
		if !ok {
			continue
		}
		cur[w.Reg] = w.Value
		c.Writes = append(c.Writes, w)
	}
	c.Stops = stops
	c.Elapsed = time.Since(start)
	Build(c)
	return c, nil
}

// ioVisible tells whether the I/O area is mapped at $D000 for a 6510 port
// value: LORAM or HIRAM set, and CHAREN set.
func ioVisible(port1 uint8) bool { return port1&3 != 0 && port1&4 != 0 }

// writeOf finds what a stop stored. The value comes from the CPU registers
// when the instruction is a plain store (the registers are the same after
// it), else the register is read back.
func writeOf(ctx context.Context, drv Driver, h Hit, cur *[RegCount]byte) (Write, bool, error) {
	w := Write{Line: h.Line, Cycle: h.Cycle, PC: h.PC}
	if !h.HasAccess {
		// The address is unknown: compare the registers with the image.
		b, err := drv.Read(ctx, 0xD000, RegCount)
		if err != nil {
			return w, false, err
		}
		for i := 0; i < RegCount && i < len(b); i++ {
			if i == RegRaster {
				continue // reads the beam
			}
			v, old := b[i], cur[i]
			if i == RegCtrl1 {
				v, old = v&0x7F, old&0x7F
			}
			if v != old {
				w.Reg, w.Value = uint8(i), v
				if i == RegCtrl1 {
					w.Value = cur[i]&0x80 | v
				}
				return w, true, nil
			}
		}
		return w, false, nil
	}
	reg := h.Addr & 0x3F
	if h.Addr < 0xD000 || h.Addr > 0xD3FF || reg >= RegCount {
		return w, false, nil
	}
	w.Reg = uint8(reg)
	op, err := drv.Read(ctx, h.PC, 1)
	if err != nil {
		return w, false, err
	}
	if len(op) == 1 {
		if v, ok := StoreValue(op[0], h.A, h.X, h.Y); ok {
			w.Value = v
			return w, true, nil
		}
	}
	if w.Reg == RegRaster {
		// A read-modify-write of $D012 reads the beam, not the compare value.
		w.Value = cur[RegRaster]
		return w, true, nil
	}
	b, err := drv.Read(ctx, 0xD000+uint16(reg), 1)
	if err != nil {
		return w, false, err
	}
	if len(b) == 1 {
		w.Value = b[0]
		if w.Reg == RegCtrl1 {
			w.Value = cur[RegCtrl1]&0x80 | b[0]&0x7F
		}
	}
	return w, true, nil
}

// StoreValue is the value a plain store instruction (STA, STX, STY, SAX)
// writes, from the CPU registers; false for any other opcode.
func StoreValue(op, a, x, y uint8) (uint8, bool) {
	switch op {
	case 0x85, 0x95, 0x8D, 0x9D, 0x99, 0x81, 0x91: // STA
		return a, true
	case 0x86, 0x96, 0x8E: // STX
		return x, true
	case 0x84, 0x94, 0x8C: // STY
		return y, true
	case 0x87, 0x97, 0x8F, 0x83: // SAX
		return a & x, true
	}
	return 0, false
}

// Build fills the rows of a capture from its Initial image, its Writes (in
// time order) and its Timing.
func Build(c *Capture) {
	n := c.Timing.Lines
	c.Rows = make([]Row, n)
	cur := c.Initial
	irq := map[int]bool{}
	ctrl1, rasterReg := c.Initial[RegCtrl1], c.Initial[RegRaster]
	wi := 0
	den := false
	for line := 0; line < n; line++ {
		first := wi
		bad := false
		// The bad line condition is evaluated at the start of the line's
		// display cycles (about cycle 14), with the Y scroll then.
		check := func() {
			if line >= 0x30 && line <= 0xF7 && den && line&7 == int(cur[RegCtrl1]&7) {
				bad = true
			}
		}
		if line == 0x30 {
			den = cur[RegCtrl1]&0x10 != 0
		}
		checked := false
		for wi < len(c.Writes) && c.Writes[wi].Line == line {
			w := c.Writes[wi]
			if !checked && w.Cycle >= 14 {
				check()
				checked = true
			}
			cur[w.Reg] = w.Value
			switch w.Reg {
			case RegCtrl1:
				ctrl1 = w.Value
				irq[int(rasterReg)|int(ctrl1&0x80)<<1] = true
				if line == 0x30 {
					den = w.Value&0x10 != 0
				}
			case RegRaster:
				rasterReg = w.Value
				irq[int(rasterReg)|int(ctrl1&0x80)<<1] = true
			}
			wi++
		}
		if !checked {
			check()
		}
		c.Rows[line].Regs = cur
		c.Rows[line].Bad = bad
		if wi > first {
			c.Rows[line].Writes = c.Writes[first:wi:wi]
		}
	}
	for line := range irq {
		if line >= 0 && line < n {
			c.Rows[line].IRQ = true
		}
	}
}

// IRQLines are the raster lines the program set the compare register to
// during the frame, ascending.
func (c *Capture) IRQLines() []int {
	var out []int
	for i := range c.Rows {
		if c.Rows[i].IRQ {
			out = append(out, i)
		}
	}
	return out
}

// Sprite is a sprite as a line's registers describe it.
type Sprite struct {
	N          int
	X, Y       int
	XExp, YExp bool
	OnLine     bool // the sprite covers the line
	Multicolor bool
	Behind     bool // behind the text
	Color      uint8
}

// Sprites lists the enabled sprites of a line.
func (r *Row) Sprites(line int) []Sprite {
	en := r.Regs[RegSprEn]
	var out []Sprite
	for n := 0; n < 8; n++ {
		bit := uint8(1) << n
		if en&bit == 0 {
			continue
		}
		x := int(r.Regs[2*n]) | int(r.Regs[0x10]&bit)<<(8-n)
		y := int(r.Regs[2*n+1])
		h := 21
		yexp := r.Regs[RegSprYExp]&bit != 0
		if yexp {
			h = 42
		}
		out = append(out, Sprite{
			N: n, X: x, Y: y, XExp: r.Regs[RegSprXExp]&bit != 0, YExp: yexp,
			OnLine:     line > y && line <= y+h,
			Multicolor: r.Regs[0x1C]&bit != 0,
			Behind:     r.Regs[0x1B]&bit != 0,
			Color:      r.Regs[0x27+n] & 0xF,
		})
	}
	return out
}

// Text renders the capture as a table, one line per raster line; writesOnly
// leaves out the lines without a write.
func (c *Capture) Text(writesOnly bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "VIC-II frame: %d lines, %d cycles per line, %d register writes", c.Timing.Lines, c.Timing.CyclesPerLine, len(c.Writes))
	if c.Truncated {
		b.WriteString(" (truncated)")
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "%-4s %-3s %-3s %-3s %-3s %-3s %-3s %-3s %s\n", "line", "D11", "D16", "D18", "D20", "D21", "D15", "D17", "info")
	for line := range c.Rows {
		r := &c.Rows[line]
		if writesOnly && len(r.Writes) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%-4d %02X  %02X  %02X  %02X  %02X  %02X  %02X ",
			line, r.Regs[RegCtrl1], r.Regs[RegCtrl2], r.Regs[RegMem], r.Regs[RegBorder]&0xF, r.Regs[RegBg0]&0xF, r.Regs[RegSprEn], r.Regs[RegSprYExp])
		if r.Bad {
			b.WriteString(" bad")
		}
		if r.IRQ {
			b.WriteString(" irq")
		}
		for _, w := range r.Writes {
			fmt.Fprintf(&b, " [c%d $%04X=$%02X pc=$%04X", w.Cycle, 0xD000+int(w.Reg), w.Value, w.PC)
			if w.Label != "" {
				b.WriteString(" " + w.Label)
			}
			if w.HasSrc {
				fmt.Fprintf(&b, " %s:%d", w.File, w.SrcLine)
			}
			b.WriteString("]")
		}
		b.WriteString("\n")
	}
	return b.String()
}
