// Package basicload starts a BASIC program in a C64 that has been prepared
// by another program: it waits for the BASIC prompt, puts the program into
// memory through the VICE monitor and types RUN. Nothing is reset, so an
// extension that a loader program installed (the disk version of TSB, which
// is a PRG, not a cartridge) stays in place.
//
// Everything read from the machine is bounded and checked.
package basicload

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pagezero/internal/vice/binmon"
)

// C64 memory used here (see the memory map of the BASIC V2 ROM).
const (
	zpTXTTAB   = 0x2B  // start of the BASIC program
	zpVARTAB   = 0x2D  // start of the variables
	zpARYTAB   = 0x2F  // start of the arrays
	zpSTREND   = 0x31  // end of the arrays
	zpKeyCount = 0xC6  // characters in the keyboard buffer
	keyBuffer  = 0x277 // the keyboard buffer
	zpScreen   = 0x288 // high byte of the start of screen memory
	screenSize = 1000
	maxPRG     = 2 + 0x10000
)

// Poll is the time between two looks at the machine; the prompt must be seen
// Stable looks in a row, which keeps the prompt of the boot (before an
// autostart has put the loader in) from being taken for the end of the loader.
const (
	Poll   = 150 * time.Millisecond
	Stable = 2
)

// ErrNotReady is returned when the prompt does not come before the time is up.
var ErrNotReady = errors.New("basicload: the BASIC prompt did not appear")

// readyText is READY. as screen codes.
var readyText = []byte{0x12, 0x05, 0x01, 0x04, 0x19, 0x2E}

// IsReady tells whether the screen shows READY. in some row and the keyboard
// buffer is empty. It is necessary for the prompt, not sufficient: a program
// that runs on after printing READY. looks the same. Idle tells the rest.
func IsReady(screen []byte, keys byte) bool {
	if keys != 0 {
		return false
	}
	for row := 0; row+40 <= len(screen); row += 40 {
		line := screen[row : row+40]
		for i := 0; i+len(readyText) <= len(line); i++ {
			if string(line[i:i+len(readyText)]) == string(readyText) {
				return true
			}
		}
	}
	return false
}

// The KERNAL waits for a key at the prompt in a loop at $E5CD-$E5D5
// (LDA $C6 / STA $CC / BEQ). The interrupt that blinks the cursor takes some
// of the samples, so Idle asks for most of them.
const (
	idleLo, idleHi = 0xE5CD, 0xE5D5
	idleSamples    = 8
	idleNeeded     = 6
)

// Idle tells whether the PCs sampled from the machine show it waiting for a
// key: BASIC at its prompt, not running a program.
func Idle(pcs []uint16) bool {
	n := 0
	for _, pc := range pcs {
		if pc >= idleLo && pc <= idleHi {
			n++
		}
	}
	return len(pcs) >= idleSamples && n >= idleNeeded
}

// cpuBank finds the number VICE gives to the memory the CPU sees (bank
// "cpu": RAM, ROM and I/O as banked in).
func cpuBank(ctx context.Context, c *binmon.Client) (uint16, error) {
	banks, err := c.BanksAvailable(ctx)
	if err != nil {
		return 0, err
	}
	for _, b := range banks {
		if b.Name == "cpu" {
			return b.ID, nil
		}
	}
	return 0, errors.New("basicload: VICE has no \"cpu\" memory bank")
}

type machine struct {
	c    *binmon.Client
	bank uint16
}

func newMachine(ctx context.Context, c *binmon.Client) (*machine, error) {
	b, err := cpuBank(ctx, c)
	if err != nil {
		return nil, err
	}
	return &machine{c, b}, nil
}

func (m *machine) get(ctx context.Context, start uint16, n int) ([]byte, error) {
	return m.c.MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Bank: m.bank, Start: start, End: start + uint16(n) - 1})
}

func (m *machine) set(ctx context.Context, start uint16, data []byte) error {
	return m.c.MemorySet(ctx, binmon.MemMain, m.bank, start, data, false)
}

// pcID finds the register number of the program counter.
func (m *machine) pcID(ctx context.Context) (uint8, error) {
	regs, err := m.c.RegistersAvailable(ctx, binmon.MemMain)
	if err != nil {
		return 0, err
	}
	for _, r := range regs {
		if r.Name == "PC" {
			return r.ID, nil
		}
	}
	return 0, errors.New("basicload: VICE reports no PC register")
}

// samplePC reads the program counter n times, letting the CPU run in
// between (every monitor command stops it).
func (m *machine) samplePC(ctx context.Context, id uint8, n int) ([]uint16, error) {
	var out []uint16
	for i := 0; i < n; i++ {
		regs, err := m.c.Registers(ctx, binmon.MemMain)
		if err != nil {
			return nil, err
		}
		for _, r := range regs {
			if r.ID == id {
				out = append(out, r.Value)
			}
		}
		if err := m.c.Resume(ctx); err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(17 * time.Millisecond): // about a frame
		}
	}
	return out, nil
}

// look reports whether the machine is at the BASIC prompt now. The CPU is
// running again when it returns.
func (m *machine) look(ctx context.Context, pc uint8) (ready bool, err error) {
	hi, err := m.get(ctx, zpScreen, 1)
	if err != nil {
		return false, err
	}
	page := uint16(hi[0]) << 8
	if page < 0x0200 || page > 0xF800 { // not a plausible screen: not at the prompt
		_ = m.c.Resume(ctx)
		return false, nil
	}
	screen, err := m.get(ctx, page, screenSize)
	if err != nil {
		return false, err
	}
	keys, err := m.get(ctx, zpKeyCount, 1)
	if err != nil {
		return false, err
	}
	if err := m.c.Resume(ctx); err != nil {
		return false, err
	}
	if !IsReady(screen, keys[0]) {
		return false, nil
	}
	pcs, err := m.samplePC(ctx, pc, idleSamples)
	if err != nil {
		return false, err
	}
	return Idle(pcs), nil
}

// WaitReady waits until the BASIC prompt is up and stays up (Stable looks,
// Poll apart). It gives up when ctx ends (the caller sets the bound) and
// returns ErrNotReady wrapping the reason.
func WaitReady(ctx context.Context, c *binmon.Client) error {
	m, err := newMachine(ctx, c)
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrNotReady, err)
	}
	pc, err := m.pcID(ctx)
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrNotReady, err)
	}
	stable := 0
	var last error
	for {
		ok, err := m.look(ctx, pc)
		switch {
		case err != nil && ctx.Err() == nil:
			last = err // VICE may be busy for a moment: try again
			stable = 0
		case ok:
			if stable++; stable >= Stable {
				return nil
			}
		default:
			stable = 0
		}
		select {
		case <-ctx.Done():
			if last != nil {
				return fmt.Errorf("%w (%v)", ErrNotReady, last)
			}
			return fmt.Errorf("%w (%v)", ErrNotReady, ctx.Err())
		case <-time.After(Poll):
		}
	}
}

// InjectedWait is how long WaitLoader waits for VICE's autostart to put the
// loader into memory before it looks for the prompt anyway (a loader that
// moves the BASIC pointers is never seen).
const InjectedWait = 15 * time.Second

// WaitLoader waits for a loader PRG that VICE autostarts to finish: first for
// VICE to have put it into memory (the end of the BASIC program, VARTAB, is
// the end of the loader: before that the prompt seen is the one of the boot),
// then for the prompt that follows its run.
func WaitLoader(ctx context.Context, c *binmon.Client, loader []byte) error {
	if len(loader) < 4 {
		return fmt.Errorf("basicload: %d bytes is not a loader program", len(loader))
	}
	m, err := newMachine(ctx, c)
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrNotReady, err)
	}
	want := (int(loader[0]) | int(loader[1])<<8) + len(loader) - 2
	seen, cancel := context.WithTimeout(ctx, InjectedWait)
	defer cancel()
	for injected := false; !injected; {
		if v, err := m.get(seen, zpVARTAB, 2); err == nil {
			_ = c.Resume(seen)
			injected = int(v[0])|int(v[1])<<8 == want
		}
		if injected {
			break
		}
		select {
		case <-seen.Done():
			if ctx.Err() != nil {
				return fmt.Errorf("%w (%v)", ErrNotReady, ctx.Err())
			}
			injected = true // the pointers did not show it: look for the prompt anyway
		case <-time.After(Poll):
		}
	}
	return WaitReady(ctx, c)
}

// Inject writes a BASIC program (a PRG: load address, then the lines) into
// memory, sets the BASIC pointers behind it and types RUN. The program must
// load at the start of BASIC (TXTTAB, $0801 normally). The machine is at the
// prompt; VICE stops the CPU while the monitor works, so the caller lets it
// run (binmon Resume) when it is done, or goes on with its own commands.
func Inject(ctx context.Context, c *binmon.Client, prg []byte) error {
	if len(prg) < 4 || len(prg) > maxPRG {
		return fmt.Errorf("basicload: %d bytes is not a BASIC program", len(prg))
	}
	m, err := newMachine(ctx, c)
	if err != nil {
		return err
	}
	load := uint16(prg[0]) | uint16(prg[1])<<8
	tx, err := m.get(ctx, zpTXTTAB, 2)
	if err != nil {
		return err
	}
	if start := uint16(tx[0]) | uint16(tx[1])<<8; start != load {
		return fmt.Errorf("basicload: the program loads at $%04X but BASIC starts at $%04X", load, start)
	}
	body := prg[2:]
	end := int(load) + len(body)
	if end > 0xA000 {
		return fmt.Errorf("basicload: the program ends at $%04X, above BASIC memory", end)
	}
	if err := m.set(ctx, load, body); err != nil {
		return err
	}
	lo, hi := byte(end), byte(end>>8)
	for _, p := range []uint16{zpVARTAB, zpARYTAB, zpSTREND} {
		if err := m.set(ctx, p, []byte{lo, hi}); err != nil {
			return err
		}
	}
	keys := []byte("RUN\r")
	if err := m.set(ctx, keyBuffer, keys); err != nil {
		return err
	}
	return m.set(ctx, zpKeyCount, []byte{byte(len(keys))})
}
