package sid

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"

	"pagezero/internal/m6502"
	"pagezero/internal/vicerom"
)

// BASIC tunes.
//
// An RSID tune with the BASIC flag is a BASIC program loaded at $0801 and
// started with RUN, as on a C64 that has just been switched on. BASIC V2 is
// split over two ROM chips: the interpreter is the BASIC ROM at $A000, but
// SYS (which every such tune uses), the maths functions and the cold start
// are in the KERNAL ROM chip. So a BASIC tune needs the user's BASIC and
// KERNAL images; PageZero ships neither and reads them from the VICE
// installation (internal/vicerom) when the engine is made.
//
// For such a tune the engine does not use its own stub KERNAL or driver. It
// resets the machine, lets the real KERNAL boot to the READY prompt (about
// 2.2 million cycles, a few milliseconds of host time; the SID is not clocked
// during the boot), waits for the next frame boundary, then puts the program
// in memory as LOAD would, types RUN into the keyboard buffer and begins
// frame 0. The song number minus one is left in $030C, which SYS loads into
// the accumulator.

// ROMs holds the ROM images a BASIC tune needs.
type ROMs struct {
	Basic  []byte // 8192 bytes, $A000
	Kernal []byte // 8192 bytes, $E000
	// Chargen is the character ROM (4096 bytes), optional: the VIC fetches
	// from it, and only the high nibble of colour RAM reads shows that
	// (colorbus.go).
	Chargen []byte
}

// setChargen puts the character ROM image in place (zero when it is not
// there).
func (m *c64) setChargen(b []byte) {
	if len(b) == len(m.chargen) {
		copy(m.chargen[:], b)
	} else {
		m.chargen = [0x1000]byte{}
	}
}

// Errors of BASIC tunes.
var (
	// ErrNoBASICROM: the tune is a BASIC program and the BASIC and KERNAL ROM
	// images of the user's VICE are not available.
	ErrNoBASICROM = errors.New("sid: this BASIC tune needs the BASIC and KERNAL ROM images of a VICE installation")
	// ErrBASICStart: the BASIC tune did not start.
	ErrBASICStart = errors.New("sid: the BASIC tune did not start")
)

// LoadROMs reads the BASIC and KERNAL images from the VICE installation of
// the emulator program exe. A missing or wrong-sized image gives an error
// that matches ErrNoBASICROM.
func LoadROMs(exe string) (*ROMs, error) {
	b, err := vicerom.Find(exe, vicerom.Basic)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoBASICROM, err)
	}
	k, err := vicerom.Find(exe, vicerom.Kernal)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoBASICROM, err)
	}
	r := &ROMs{Basic: b, Kernal: k}
	if c, err := vicerom.Find(exe, vicerom.Chargen); err == nil {
		r.Chargen = c
	}
	return r, nil
}

func (r *ROMs) valid() bool {
	return r != nil && len(r.Basic) == vicerom.Basic.Size() && len(r.Kernal) == vicerom.Kernal.Size()
}

// resetCycles is the length of the CPU's reset sequence in x64sc: the
// stopwatch, which VICE zeroes at a reset, reads 10 after LDX #$FF and SEI at
// $FCE2, and with these cycles the boot of the model meets VICE's to the cycle,
// with the same raster position and CIA counters (TestVICEBootAgrees). Without
// them the KERNAL's wait for raster line 0 in CINT absorbed the difference for
// the CPU, but on NTSC the CIA 1 timer ran 4 cycles off VICE's.
const resetCycles = 6

// Limits of the boot.
const (
	basicBootLimit = 8_000_000 // cycles; the boot takes about 2.2 million
	basicBootChunk = 4000      // instructions between looks at the screen
	basicTextStart = 0x0801
)

// screenShowsReady looks for READY. in the screen codes of the text screen.
func (m *c64) screenShowsReady() bool {
	pat := [...]byte{18, 5, 1, 4, 25, 46}
	base := int(m.ram[0x0288]) << 8 // the KERNAL keeps the screen page here
	if base < 0x0200 || base > 0xF800-1000 {
		base = 0x0400
	}
	scr := m.ram[base : base+1000]
	for i := 0; i+len(pat) <= len(scr); i++ {
		if scr[i] == pat[0] && scr[i+1] == pat[1] && scr[i+2] == pat[2] && scr[i+3] == pat[3] && scr[i+4] == pat[4] && scr[i+5] == pat[5] {
			return true
		}
	}
	return false
}

// bootROMs boots the real ROMs to the READY prompt (from the boot cache when
// it has the boot) and runs on to the next frame boundary, which it returns:
// frame 0 starts there. With waitLoop it also learns the KERNAL's wait for a
// key, so that it can be skipped. The chips are already reset.
func (e *Engine) bootROMs(waitLoop bool) (uint64, error) {
	m := e.m
	for _, d := range m.sids {
		d.skip = true // the boot makes no sound
	}
	defer func() {
		for _, d := range m.sids {
			d.skip = false
		}
	}()
	step := func() error { return m.bootStep(e.trace) }
	// The boot to READY is the same every time for one pair of ROM images and
	// one video standard: do it once and restore the machine after that
	// (bootcache.go).
	key := e.bootKey()
	if snap := bootCache.get(key); snap != nil {
		e.restoreBoot(snap)
	} else {
		for _, d := range m.sids {
			d.bootLog = d.bootLog[:0]
		}
		if err := m.bootToReady(e.trace); err != nil {
			return 0, err
		}
		bootCache.put(key, e.takeBoot())
	}
	if waitLoop {
		// The CPU sits in the KERNAL's wait for a key: find the loop, so that
		// it can be skipped (waitloop.go).
		if err := e.learnWaitLoop(); err != nil {
			return 0, err
		}
	}
	// Run on to the next frame boundary, so that frame 0 starts at raster
	// line 0.
	start := (m.cpu.Cycles/m.frameCyc + 1) * m.frameCyc
	for m.cpu.Cycles < start {
		if err := step(); err != nil {
			return 0, err
		}
	}
	return start, nil
}

// bootStep runs one instruction of the boot.
func (m *c64) bootStep(trace func(*m6502.CPU)) error {
	m.sync()
	if trace != nil {
		trace(m.cpu)
	}
	m.cpu.Step()
	if m.cpu.Jammed {
		return fmt.Errorf("%w: the CPU jammed at $%04X during the boot", ErrBASICStart, m.cpu.JamPC)
	}
	return nil
}

// bootToReady resets the CPU of a machine that has the ROMs and runs the boot
// until the screen shows READY.
func (m *c64) bootToReady(trace func(*m6502.CPU)) error {
	m.cpu.Reset()
	// The reset sequence of the CPU takes resetCycles before the first
	// opcode is fetched; the CIAs and the VIC run meanwhile.
	m.cpu.Cycles = resetCycles
	for m.cpu.Cycles < basicBootLimit {
		for i := 0; i < basicBootChunk; i++ {
			if err := m.bootStep(trace); err != nil {
				return err
			}
		}
		if m.screenShowsReady() {
			return nil
		}
	}
	return fmt.Errorf("%w: BASIC did not reach READY within %d cycles", ErrBASICStart, basicBootLimit)
}

// bootedLowRAM is $0000-$02FF of a machine that the ROMs booted to READY:
// the zero page, the stack page and the KERNAL's variables, as BASIC and the
// KERNAL leave them. A PSID tune starts on the stub KERNAL, but the bytes it
// reads there without writing them first are those of a booted machine, as
// in every real player (Prohibition reads $FF, which the boot leaves at $20:
// the sign of the "BYTES FREE" number). The values come from a boot of the
// user's ROMs at run time, once per ROM set and video standard.
type lowRAM [0x300]byte

type lowRAMKey struct {
	roms [sha256.Size]byte
	pal  bool
}

var lowRAMCache struct {
	mu   sync.Mutex
	vals map[lowRAMKey]*lowRAM
}

// bootedLowRAM returns the low RAM of the booted machine for the engine's
// ROMs and video standard: from the boot cache when an RSID or BASIC tune
// booted already, from a boot of a scratch machine otherwise.
func (e *Engine) bootedLowRAM() (*lowRAM, error) {
	bk := e.bootKey()
	if snap := bootCache.get(bk); snap != nil {
		var r lowRAM
		copy(r[:], snap.ram[:len(r)])
		return &r, nil
	}
	k := lowRAMKey{roms: bk.roms, pal: bk.pal}
	lowRAMCache.mu.Lock()
	r := lowRAMCache.vals[k]
	lowRAMCache.mu.Unlock()
	if r != nil {
		return r, nil
	}
	m := newC64(int(e.m.frameCyc), int(e.m.cyclesLine), e.m.cia[0].tod.num, e.m.cia[0].tod.den)
	copy(m.basic[:], e.cfg.ROMs.Basic)
	copy(m.kernal[:], e.cfg.ROMs.Kernal)
	m.setChargen(e.cfg.ROMs.Chargen)
	m.hasROM = true
	m.reset()
	if err := m.bootToReady(nil); err != nil {
		return nil, err
	}
	r = new(lowRAM)
	copy(r[:], m.ram[:len(r)])
	lowRAMCache.mu.Lock()
	if lowRAMCache.vals == nil || len(lowRAMCache.vals) >= bootCacheMax {
		lowRAMCache.vals = map[lowRAMKey]*lowRAM{}
	}
	lowRAMCache.vals[k] = r
	lowRAMCache.mu.Unlock()
	return r, nil
}

// startBASIC boots the real ROMs and starts the tune's program. The chips
// are already reset.
func (e *Engine) startBASIC(song int) error {
	t, m := e.tune, e.m
	if t.LoadAddr != basicTextStart {
		return fmt.Errorf("%w: the program must load at $0801, this one at $%04X", ErrBASICStart, t.LoadAddr)
	}
	start, err := e.bootROMs(true)
	if err != nil {
		return err
	}
	// What LOAD does: the program in memory and VARTAB after it.
	copy(m.ram[t.LoadAddr:], t.Data)
	end := t.EndAddr()
	m.ram[0x2D], m.ram[0x2E] = byte(end), byte(end>>8)
	m.ram[0x030C] = byte(song - 1) // the accumulator of SYS
	// RUN, typed into the keyboard buffer.
	copy(m.ram[0x0277:], "RUN\r")
	m.ram[0x00C6] = 4
	for _, d := range m.sids {
		d.last = m.cpu.Cycles
		d.out = d.out[:0]
	}
	e.idle = 0xFFFF // no driver, no idle loop; the wait loop is e.wait
	e.song = song
	e.frame = 0
	e.base = start
	e.started = true
	return nil
}
