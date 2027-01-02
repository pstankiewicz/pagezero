package gametest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"pagezero/internal/preload"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The KERNAL IRQ ends at this address on the C64 (the PLA before the RTI,
// after the keyboard scan wrote $DC00). The joystick state is written again
// here because the scan overwrites the latch of CIA 1 port A.
const kernalIRQEnd = 0xEA81

// frameWait bounds the wait for one frame boundary (a frame takes
// milliseconds, even in a program that does not touch the raster).
const frameWait = 30 * time.Second

// Driver is a [Machine] on a VICE binary monitor connection.
//
// Joystick input: VICE has no monitor command for the joystick, so the
// state is written into CIA 1 (port 2: $DC00 and its direction register
// $DC02, port 1: $DC01 and $DC03). With the low five direction bits set to
// output, a read of the port returns the latch (VICE reads
// "(latch | ~direction) & pins"), so the program sees the state we wrote.
// The state is written at every frame boundary and at the end of the KERNAL
// IRQ. Recording does the reverse: it sets the direction registers to
// input for a moment and reads the pins.
type Driver struct {
	c      *binmon.Client
	ids    map[string]uint8
	banks  map[string]uint16 // memory banks by name (nil: not asked yet)
	frameC uint32            // the frame checkpoint (0: none yet)
	irqC   uint32            // the checkpoint at the end of the KERNAL IRQ (0: none)
	atZero bool              // the last stop was on raster line 0
	joy    [3]byte
	// injected is set once a joystick state was written; from then on an
	// idle state is written too.
	injected bool
	lastHit  uint32
	// IRQHits counts the stops at the end of the KERNAL IRQ.
	IRQHits int
	// Preload is written into RAM after the boot to the prompt, just before
	// the program is loaded.
	Preload []preload.Block
}

var _ Machine = (*Driver)(nil)

// NewDriver prepares a driver for a connected, stopped emulator.
func NewDriver(ctx context.Context, c *binmon.Client) (*Driver, error) {
	rs, err := c.RegistersAvailable(ctx, binmon.MemMain)
	if err != nil {
		return nil, err
	}
	d := &Driver{c: c, ids: map[string]uint8{}}
	for _, r := range rs {
		d.ids[r.Name] = r.ID
	}
	for _, n := range []string{"A", "X", "Y", "SP", "PC", "LIN"} {
		if _, ok := d.ids[n]; !ok {
			return nil, fmt.Errorf("gametest: the emulator has no register %s", n)
		}
	}
	return d, nil
}

// waitStop waits for the next stop of the CPU. A checkpoint hit sets
// d.lastHit (0 for another reason).
func (d *Driver) waitStop(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, frameWait)
	defer cancel()
	d.lastHit = 0
	for {
		select {
		case m, ok := <-d.c.Events():
			if !ok {
				return d.c.Err()
			}
			ev, err := binmon.DecodeEvent(m)
			if err != nil {
				continue
			}
			switch e := ev.(type) {
			case binmon.CheckpointHit:
				if e.Checkpoint.Hit {
					d.lastHit = e.Checkpoint.Number
				}
			case binmon.Stopped:
				return nil
			case binmon.Jam:
				return fmt.Errorf("the CPU jammed at $%04x", e.PC)
			}
		case <-d.c.Done():
			return d.c.Err()
		case <-ctx.Done():
			return fmt.Errorf("gametest: no frame boundary reached: %w", ctx.Err())
		}
	}
}

func (d *Driver) drainEvents() {
	for {
		select {
		case <-d.c.Events():
		default:
			return
		}
	}
}

// maxBootFrames bounds the wait for the BASIC prompt after the power cycle
// (it comes after about 120 frames).
const maxBootFrames = 600

// Boot power cycles the machine, runs it frame by frame until the BASIC
// prompt shows, puts the program (the bytes of a PRG file) into memory and
// sets the program counter to entry. That stop is frame 0.
//
// The program is not started with VICE's autostart: its timing depends on
// the host (measured: the jiffy clock at the program's start differed by up
// to 8 between runs), so a replay would not be cycle for cycle the same as
// the recording. Counting frames from the power cycle and injecting the
// program makes every start identical.
func (d *Driver) Boot(ctx context.Context, prg []byte, entry uint16) error {
	load, end, err := d.bootToPrompt(ctx, prg)
	if err != nil {
		return err
	}
	if err := d.loadPRG(ctx, prg, load, end); err != nil {
		return err
	}
	_, err = d.c.RegistersSet(ctx, binmon.MemMain, []binmon.RegisterValue{{ID: d.ids["PC"], Value: entry}})
	return err
}

// BootCart power cycles the machine with the cartridge that was attached at
// the start: the cartridge's own code runs from the reset, nothing is
// injected. The stop right after the reset is frame 0, so frames count from
// the cartridge's start.
func (d *Driver) BootCart(ctx context.Context) error {
	if err := d.c.Reset(ctx, binmon.ResetHard); err != nil {
		return err
	}
	d.drainEvents()
	d.atZero = false
	return d.ensureFrameCP(ctx)
}

// BootBasic is Boot for a program that has no machine code entry (a pure
// BASIC program): the program is put in memory as LOAD does (the BASIC
// pointers $2B-$32 and $AE point at it) and RUN and return are typed into the
// keyboard buffer. Frame 0 is the stop on which RUN is waiting in the
// buffer: the program starts during the frames after it. The machine is at
// the BASIC prompt, as after a real LOAD.
func (d *Driver) BootBasic(ctx context.Context, prg []byte) error {
	if len(prg) < 3 || prg[0] != 0x01 || prg[1] != 0x08 {
		return errors.New("gametest: a BASIC program has to load at $0801")
	}
	load, end, err := d.bootToPrompt(ctx, prg)
	if err != nil {
		return err
	}
	if err := d.loadPRG(ctx, prg, load, end); err != nil {
		return err
	}
	return d.Type(ctx, "RUN\r")
}

// bootToPrompt power cycles the machine and runs it to the BASIC prompt. It
// returns the load address and the end address (after the last byte) of prg.
func (d *Driver) bootToPrompt(ctx context.Context, prg []byte) (load, end int, err error) {
	if len(prg) < 3 {
		return 0, 0, errors.New("gametest: the program file is empty")
	}
	load = int(prg[0]) | int(prg[1])<<8
	end = load + len(prg) - 2
	if end > 0xD000 {
		return 0, 0, errors.New("gametest: the program reaches $D000; only programs in RAM below the I/O area can be tested")
	}
	if err := d.c.Reset(ctx, binmon.ResetHard); err != nil {
		return 0, 0, err
	}
	d.drainEvents()
	d.atZero = false
	if err := d.ensureFrameCP(ctx); err != nil {
		return 0, 0, err
	}
	for i := 0; ; i++ {
		if i > maxBootFrames {
			return 0, 0, errors.New("gametest: the BASIC prompt did not come up after the reset")
		}
		if err := d.NextFrame(ctx); err != nil {
			return 0, 0, err
		}
		scr, err := d.Read(ctx, 0x0400, 1000)
		if err != nil {
			return 0, 0, err
		}
		if strings.Contains(ScreenText(scr), "ready.") {
			break
		}
	}
	return load, end, nil
}

// loadPRG puts the program into memory and sets the end of the program for
// BASIC (start of variables, arrays and free memory) and for the loader. The
// start of BASIC ($2B) is the C64's $0801.
func (d *Driver) loadPRG(ctx context.Context, prg []byte, load, end int) error {
	for _, b := range d.Preload {
		if err := d.c.MemorySet(ctx, binmon.MemMain, 0, b.Addr, b.Data, false); err != nil {
			return fmt.Errorf("preload %s: %w", b.Name, err)
		}
	}
	if err := d.c.MemorySet(ctx, binmon.MemMain, 0, uint16(load), prg[2:], false); err != nil {
		return err
	}
	if load == 0x0801 {
		if err := d.c.MemorySet(ctx, binmon.MemMain, 0, 0x2B, []byte{0x01, 0x08}, false); err != nil {
			return err
		}
	}
	e := []byte{byte(end), byte(end >> 8)}
	for _, a := range []uint16{0x2D, 0x2F, 0x31, 0xAE} {
		if err := d.c.MemorySet(ctx, binmon.MemMain, 0, a, e, false); err != nil {
			return err
		}
	}
	return nil
}

// BootSnapshot restores a VICE snapshot; the state it holds is frame 0.
func (d *Driver) BootSnapshot(ctx context.Context, path string) error {
	if err := d.c.Undump(ctx, path); err != nil {
		return err
	}
	d.atZero = false
	return nil
}

// Dump writes a snapshot of the stopped machine.
func (d *Driver) Dump(ctx context.Context, path string) error {
	return d.c.Dump(ctx, path, false, false)
}

func (d *Driver) ensureFrameCP(ctx context.Context) error {
	if d.frameC != 0 {
		return nil
	}
	cp, err := d.c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: 0, End: 0xFFFF, Op: binmon.OpExec, Stop: true, Enabled: true})
	if err != nil {
		return err
	}
	d.frameC = cp.Number
	return nil
}

// runTo resumes until the frame checkpoint (with its condition set) hits;
// stops at the KERNAL IRQ hook write the joystick again and go on.
func (d *Driver) runTo(ctx context.Context, cond string) error {
	if err := d.c.ConditionSet(ctx, d.frameC, cond); err != nil {
		return err
	}
	for {
		d.drainEvents()
		if err := d.c.Resume(ctx); err != nil {
			return err
		}
		if err := d.waitStop(ctx); err != nil {
			return err
		}
		switch {
		case d.lastHit == d.frameC && d.frameC != 0:
			return nil
		case d.irqC != 0 && d.lastHit == d.irqC:
			d.IRQHits++
			if err := d.applyJoy(ctx); err != nil {
				return err
			}
		default:
			return fmt.Errorf("gametest: the program stopped unexpectedly (checkpoint %d)", d.lastHit)
		}
	}
}

// NextFrame implements [Machine].
func (d *Driver) NextFrame(ctx context.Context) error {
	if err := d.ensureFrameCP(ctx); err != nil {
		return err
	}
	if err := d.applyJoy(ctx); err != nil {
		return err
	}
	if !d.atZero {
		// Not on line 0: the next frame boundary is the next time it is reached.
		if err := d.runTo(ctx, "RL == $0"); err != nil {
			return err
		}
	} else {
		// On line 0: leave it first, or the next instruction would hit again.
		if err := d.runTo(ctx, "RL != $0"); err != nil {
			return err
		}
		if err := d.runTo(ctx, "RL == $0"); err != nil {
			return err
		}
	}
	d.atZero = true
	return nil
}

// Read implements [Machine].
func (d *Driver) Read(ctx context.Context, addr uint16, n int) ([]byte, error) {
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("gametest: read of %d bytes at $%04x", n, addr)
	}
	return d.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: addr, End: addr + uint16(n) - 1})
}

// ReadBank reads n bytes from a named bank of the machine ("ram", "io",
// "cpu"), without side effects. A machine without that bank (no banking)
// gives the default bank.
func (d *Driver) ReadBank(ctx context.Context, bank string, addr uint16, n int) ([]byte, error) {
	if n <= 0 || int(addr)+n > 0x10000 {
		return nil, fmt.Errorf("gametest: read of %d bytes at $%04x", n, addr)
	}
	id, err := d.bankID(ctx, bank)
	if err != nil {
		return nil, err
	}
	return d.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: id, Start: addr, End: addr + uint16(n) - 1})
}

// bankID is the id of a named memory bank (0, the default bank, when the
// machine has no such bank).
func (d *Driver) bankID(ctx context.Context, bank string) (uint16, error) {
	if d.banks == nil {
		bs, err := d.c.BanksAvailable(ctx)
		if err != nil {
			return 0, err
		}
		d.banks = map[string]uint16{}
		for _, b := range bs {
			d.banks[b.Name] = b.ID
		}
	}
	return d.banks[bank], nil
}

// Regs implements [Machine].
func (d *Driver) Regs(ctx context.Context) (Regs, error) {
	vs, err := d.c.Registers(ctx, binmon.MemMain)
	if err != nil {
		return Regs{}, err
	}
	var r Regs
	for _, v := range vs {
		switch v.ID {
		case d.ids["A"]:
			r.A = byte(v.Value)
		case d.ids["X"]:
			r.X = byte(v.Value)
		case d.ids["Y"]:
			r.Y = byte(v.Value)
		case d.ids["SP"]:
			r.SP = byte(v.Value)
		case d.ids["PC"]:
			r.PC = v.Value
		}
	}
	return r, nil
}

// Write implements [Machine].
func (d *Driver) Write(ctx context.Context, addr uint16, data []byte) error {
	if len(data) == 0 || int(addr)+len(data) > 0x10000 {
		return fmt.Errorf("gametest: write of %d bytes at $%04x", len(data), addr)
	}
	return d.c.MemorySet(ctx, binmon.MemMain, 0, addr, data, true)
}

// Type implements [Machine].
func (d *Driver) Type(ctx context.Context, text string) error {
	for len(text) > 0 {
		n := min(len(text), binmon.MaxKeyboardFeed)
		if err := d.c.KeyboardFeed(ctx, text[:n]); err != nil {
			return err
		}
		text = text[n:]
	}
	return nil
}

// SetDrive8 implements [Machine]: the emulator is stopped at the frame
// boundary, so the resource change needs no resume.
func (d *Driver) SetDrive8(ctx context.Context, off bool) error {
	return vice.SetDrive8(ctx, d.c, off)
}

// SetJoy implements [Machine].
func (d *Driver) SetJoy(ctx context.Context, port int, state byte) error {
	if port < 1 || port > 2 {
		return fmt.Errorf("gametest: joystick port %d", port)
	}
	d.joy[port] = state & 0x1F
	if state != 0 && d.irqC == 0 {
		cp, err := d.c.CheckpointSet(ctx, binmon.CheckpointSpec{Start: kernalIRQEnd, End: kernalIRQEnd, Op: binmon.OpExec, Stop: true, Enabled: true})
		if err != nil {
			return err
		}
		d.irqC = cp.Number
	}
	return nil
}

// applyJoy writes the joystick state into CIA 1 (see [Driver]).
func (d *Driver) applyJoy(ctx context.Context) error {
	if !d.injected && d.joy[1] == 0 && d.joy[2] == 0 {
		return nil
	}
	d.injected = true
	// The "io" bank, not the CPU view: with $01 = $34 the CPU view of
	// $DC00-$DC03 is RAM, which must not change.
	io, err := d.bankID(ctx, "io")
	if err != nil {
		return err
	}
	cur, err := d.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: io, Start: 0xDC00, End: 0xDC03})
	if err != nil {
		return err
	}
	return d.c.MemorySet(ctx, binmon.MemMain, io, 0xDC00, joyBytes(cur, d.joy), true)
}

// joyBytes is the new content of $DC00-$DC03 for the joystick state: the
// low five bits of the ports are the inverted state, those of the direction
// registers are output.
func joyBytes(cur []byte, joy [3]byte) []byte {
	b := []byte{cur[0], cur[1], cur[2] | 0x1F, cur[3] | 0x1F}
	b[0] = b[0]&^0x1F | ^joy[2]&0x1F
	b[1] = b[1]&^0x1F | ^joy[1]&0x1F
	return b
}

// Pins reads the joystick pins of both ports (bit set: pressed): it makes
// the direction registers input for the moment of the read, then restores
// them.
func (d *Driver) Pins(ctx context.Context) (joy1, joy2 byte, err error) {
	io, err := d.bankID(ctx, "io")
	if err != nil {
		return 0, 0, err
	}
	cur, err := d.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: io, Start: 0xDC02, End: 0xDC03})
	if err != nil {
		return 0, 0, err
	}
	if err = d.c.MemorySet(ctx, binmon.MemMain, io, 0xDC02, []byte{0, 0}, true); err != nil {
		return 0, 0, err
	}
	pins, err := d.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: io, Start: 0xDC00, End: 0xDC01, SideEffects: true})
	if err2 := d.c.MemorySet(ctx, binmon.MemMain, io, 0xDC02, cur, true); err == nil {
		err = err2
	}
	if err != nil {
		return 0, 0, err
	}
	return ^pins[1] & 0x1F, ^pins[0] & 0x1F, nil
}

// Close removes the driver's checkpoints; the emulator is left stopped.
func (d *Driver) Close(ctx context.Context) {
	for _, n := range []uint32{d.frameC, d.irqC} {
		if n != 0 {
			_ = d.c.CheckpointDelete(ctx, n)
		}
	}
	d.frameC, d.irqC = 0, 0
}

// ErrNoEntry is returned by Entry for a program without a BASIC start line.
var ErrNoEntry = errors.New("the program has no BASIC SYS line; set entry in the test")

// Entry finds where a PRG starts: the address after SYS in a BASIC line at
// $0801 (a stub such as "10 SYS 2061").
func Entry(prg []byte) (uint16, error) {
	if len(prg) < 8 || prg[0] != 0x01 || prg[1] != 0x08 {
		return 0, ErrNoEntry
	}
	// prg[2:4] is the link, [4:6] the line number, then the tokens.
	i := 6
	for i < len(prg) && prg[i] == ' ' {
		i++
	}
	if i >= len(prg) || prg[i] != 0x9E { // SYS
		return 0, ErrNoEntry
	}
	i++
	for i < len(prg) && prg[i] == ' ' {
		i++
	}
	v, n := 0, 0
	for i < len(prg) && prg[i] >= '0' && prg[i] <= '9' && n < 6 {
		v = v*10 + int(prg[i]-'0')
		i++
		n++
	}
	if n == 0 || v > 0xFFFF {
		return 0, ErrNoEntry
	}
	return uint16(v), nil
}
