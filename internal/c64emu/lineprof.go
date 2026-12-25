package c64emu

// The BASIC line profile: every CPU cycle a program spends is added to the
// BASIC line the interpreter is on (CURLIN, $39/$3A in RAM), including the
// time of the ROM routines and the interrupts that run while it is there.
// Starts of a line are counted where the interpreter's NEWSTT stores the
// number of the new line (STA $3A at $A7D6 of the C64 BASIC ROM), so NEXT
// and RETURN, which go on in the middle of a line, are not starts.
//
// CURLIN keeps the last line while BASIC waits at READY (it turns $FFxx
// only once a command is typed), so the program counts as running from a
// line start at NEWSTT to the next READY ($A474, reached by END, STOP, the
// last line and every error). Cycles outside that, and in direct mode
// (CURLIN $FFxx), go to Direct. With a BASIC ROM that does not have the
// known code there, only CURLIN is looked at and no starts are counted.

// newsttStore is the STA $3A of NEWSTT that makes a line current, and
// newsttCode the ROM bytes from $A7CF to it: LDA ($7A),Y; STA $39; INY;
// LDA ($7A),Y; STA $3A.
const newsttStore = 0xA7D6

var newsttCode = [...]byte{0xB1, 0x7A, 0x85, 0x39, 0xC8, 0xB1, 0x7A, 0x85, 0x3A}

// readyEntry is READY, and basicReadyCode its first bytes: LDA #$76; LDY #$A3;
// JSR $AB1E (print "READY.").
const readyEntry = 0xA474

var basicReadyCode = [...]byte{0xA9, 0x76, 0xA0, 0xA3, 0x20, 0x1E, 0xAB}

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
	// Running says a program line started and READY was not reached
	// since (known ROM only).
	Running bool
}

// StartLineProfile starts a new BASIC line profile (dropping one that runs).
// It costs one check per instruction while it runs and nothing when off.
func (m *Machine) StartLineProfile() *LineProfile {
	p := &LineProfile{CountsStarts: m.basicHas(newsttStore-7, newsttCode[:]) && m.basicHas(readyEntry, basicReadyCode[:])}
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

func (m *Machine) basicHas(addr int, code []byte) bool {
	off := addr - 0xA000
	for i, b := range code {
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
	if p.CountsStarts && pc >= 0 && m.rmap[0xA] == mBasic {
		switch pc {
		case newsttStore:
			p.Running = hi != 0xFF
			if p.Running {
				p.Starts[int(lo)|int(hi)<<8]++
			}
		case readyEntry:
			p.Running = false
		}
	}
	if hi == 0xFF || p.CountsStarts && !p.Running {
		p.Direct += cycles
		return
	}
	p.Cycles[int(lo)|int(hi)<<8] += cycles
}
