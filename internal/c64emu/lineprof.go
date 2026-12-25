package c64emu

// The BASIC line profile: every CPU cycle is added to the BASIC line the
// interpreter is on (CURLIN, $39/$3A in RAM), including the time of the ROM
// routines and the interrupts that run while it is there. A cycle in direct
// mode (CURLIN $FFxx) goes to Direct. Starts of a line are counted where the
// interpreter's NEWSTT stores the number of the new line (STA $3A at $A7D6
// of the C64 BASIC ROM), so NEXT and RETURN, which go on in the middle of a
// line, are not starts.

// newsttStore is the STA $3A of NEWSTT that makes a line current, and
// newsttCode the ROM bytes from $A7CF to it: LDA ($7A),Y; STA $39; INY;
// LDA ($7A),Y; STA $3A.
const newsttStore = 0xA7D6

var newsttCode = [...]byte{0xB1, 0x7A, 0x85, 0x39, 0xC8, 0xB1, 0x7A, 0x85, 0x3A}

// LineProfile holds the counts of a BASIC line profile. Cycles and Starts
// are indexed by the value of CURLIN; they are written on the machine's
// goroutine only.
type LineProfile struct {
	Cycles  [0xFF00]uint64
	Starts  [0xFF00]uint64
	Direct  uint64 // cycles in direct mode
	Elapsed uint64 // every cycle since the start
	// CountsStarts says the BASIC ROM has the known NEWSTT, so Starts is
	// counted; with another ROM only the cycles are.
	CountsStarts bool
}

// StartLineProfile starts a new BASIC line profile (dropping one that runs).
// It costs one check per instruction while it runs and nothing when off.
func (m *Machine) StartLineProfile() *LineProfile {
	p := &LineProfile{CountsStarts: m.basicHasNewstt()}
	m.lprof = p
	return p
}

// LineProfile returns the running profile, or nil.
func (m *Machine) LineProfile() *LineProfile { return m.lprof }

// StopLineProfile ends the profile and returns it (nil when none runs).
func (m *Machine) StopLineProfile() *LineProfile {
	p := m.lprof
	m.lprof = nil
	return p
}

func (m *Machine) basicHasNewstt() bool {
	off := newsttStore - 7 - 0xA000
	for i, b := range newsttCode {
		if m.basic[off+i] != b {
			return false
		}
	}
	return true
}

// lineTick adds the cycles of one step to the current line; pc is the
// address of the instruction that ran (-1 for an interrupt sequence or a
// trap).
func (m *Machine) lineTick(p *LineProfile, pc int, cycles uint64) {
	p.Elapsed += cycles
	lo, hi := m.ram[0x39], m.ram[0x3A]
	if hi == 0xFF {
		p.Direct += cycles
		return
	}
	line := int(lo) | int(hi)<<8
	p.Cycles[line] += cycles
	if pc == newsttStore && p.CountsStarts && m.rmap[0xA] == mBasic {
		p.Starts[line]++
	}
}
