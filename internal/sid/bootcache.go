package sid

import (
	"crypto/sha256"
	"sync"

	"pagezero/internal/m6502"
)

// The BASIC boot, once.
//
// The KERNAL boot of a BASIC tune (basic.go) is the same every time for one
// pair of ROM images and one video standard: the machine starts from the same
// state, nothing else is attached, and the SID is not clocked. So the engine
// runs it once and keeps the machine as it is at the READY prompt; every later
// Start (a new song, a seek, a loop, another engine) copies that state back,
// which takes microseconds instead of 40 ms.
//
// What is kept is what the boot can change: the RAM, the colour RAM, the
// processor port, the CIAs, the VIC registers and timing state, the CPU, and
// the writes the boot made to the SID chips (they are replayed on the reset
// chips: the chips were not clocked, so the writes make the same state). A
// test compares a restored machine with a fresh boot, and the audio of both.

type bootKey struct {
	roms     [sha256.Size]byte
	pal      bool
	extraSID string // the addresses of the SIDs: the boot writes the first only, but keep them apart
}

// bootSnap is the machine at READY.
type bootSnap struct {
	ram          [0x10000]byte
	colorRAM     [0x400]byte
	ddr, port    byte
	pp           portState
	cia          [2]cia
	last         [2]uint64
	vic          [0x40]byte
	vicFlags     byte
	vicLast      uint64
	vicAt        uint64
	vs           vicState
	changes, ios uint64
	cpu          m6502.CPU
	sidLog       [][]byte
}

// bootCacheType keeps a few snapshots (one per ROM set and standard in use).
type bootCacheType struct {
	mu    sync.Mutex
	snaps map[bootKey]*bootSnap
	off   bool // for tests: do not use or fill the cache
	boots int  // the boots that ran
}

const bootCacheMax = 8

var bootCache bootCacheType

func (c *bootCacheType) get(k bootKey) *bootSnap {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.off {
		return nil
	}
	return c.snaps[k]
}

func (c *bootCacheType) put(k bootKey, s *bootSnap) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.boots++
	if c.off {
		return
	}
	if c.snaps == nil || len(c.snaps) >= bootCacheMax {
		c.snaps = map[bootKey]*bootSnap{}
	}
	c.snaps[k] = s
}

// clear drops the snapshots.
func (c *bootCacheType) clear() {
	c.mu.Lock()
	c.snaps = nil
	c.mu.Unlock()
}

func (e *Engine) bootKey() bootKey {
	h := sha256.New()
	h.Write(e.cfg.ROMs.Basic)
	h.Write(e.cfg.ROMs.Kernal)
	h.Write(e.cfg.ROMs.Chargen) // the boot reads the colour RAM (colorbus.go)
	k := bootKey{pal: e.timing.Name == "PAL"}
	copy(k.roms[:], h.Sum(nil))
	for _, d := range e.m.sids {
		k.extraSID += string(rune(d.base))
	}
	return k
}

// takeBoot copies the machine as it is.
func (e *Engine) takeBoot() *bootSnap {
	m := e.m
	s := &bootSnap{
		ram: m.ram, colorRAM: m.colorRAM, ddr: m.ddr, port: m.port, pp: m.pp,
		cia: m.cia, last: m.last, vic: m.vic, vicFlags: m.vicFlags, vicLast: m.vicLast, vicAt: m.vicAt,
		vs: m.vs, changes: m.changes, ios: m.ios, cpu: *m.cpu,
	}
	s.vs.win = append([]baWin(nil), m.vs.win...)
	for _, d := range m.sids {
		s.sidLog = append(s.sidLog, append([]byte(nil), d.bootLog...))
	}
	return s
}

// restoreBoot puts the machine back to a snapshot. The chips must be reset.
func (e *Engine) restoreBoot(s *bootSnap) {
	m := e.m
	m.ram, m.colorRAM, m.ddr, m.port, m.pp = s.ram, s.colorRAM, s.ddr, s.port, s.pp
	m.cia, m.last = s.cia, s.last
	m.vic, m.vicFlags, m.vicLast, m.vicAt = s.vic, s.vicFlags, s.vicLast, s.vicAt
	m.vs = s.vs
	m.vs.win = append([]baWin(nil), s.vs.win...)
	m.changes, m.ios = s.changes, s.ios
	bus := m.cpu.Bus
	*m.cpu = s.cpu
	m.cpu.Bus = bus
	for i, d := range m.sids {
		d.bootLog = append(d.bootLog[:0], s.sidLog[i]...)
		for j := 0; j+1 < len(s.sidLog[i]); j += 2 {
			d.regs[s.sidLog[i][j]] = s.sidLog[i][j+1]
			d.chip.Write(s.sidLog[i][j], s.sidLog[i][j+1])
		}
	}
}
