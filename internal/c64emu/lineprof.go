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

// gosubEntry is BASIC's GOSUB statement, and gosubCode its first bytes: LDA
// #$03; JSR $A3FB. The next start of a line after it is the line called, which
// is how a span tells the entry of a SUB from the turns of a loop that begins
// on the SUB's first line.
const gosubEntry = 0xA883

var gosubCode = [...]byte{0xA9, 0x03, 0x20, 0xFB, 0xA3}

// readyEntry is READY, and basicReadyCode its first bytes: LDA #$76; LDY #$A3;
// JSR $AB1E (print "READY.").
const readyEntry = 0xA474

var basicReadyCode = [...]byte{0xA9, 0x76, 0xA0, 0xA3, 0x20, 0x1E, 0xAB}

// The variable lookups: PTRGET searches the simple variable table from the
// first entry (VARTAB, $2D/$2E) to the end ($2F/$30), 7 bytes at a time. The
// search starts at ptrgetSearch (LDY #0, the name is in $45/$46) and ends at
// ptrgetFound (the entry is at $5F/$60) or ptrgetNew (no entry: BASIC makes
// one). ptrgetCompare is reached once per entry that was looked at. The code
// bytes of the loop are checked, so another BASIC ROM counts nothing.
const (
	ptrgetSearch  = 0xB0E7
	ptrgetCompare = 0xB0FB
	ptrgetNew     = 0xB11D
	ptrgetFound   = 0xB185
)

var ptrgetCode = [...]byte{0xA0, 0x00, 0x84, 0x10, 0xA5, 0x2D, 0xA6, 0x2E, 0x86, 0x60, 0x85, 0x5F, 0xE4, 0x30, 0xD0, 0x04,
	0xC5, 0x2F, 0xF0, 0x22, 0xA5, 0x45, 0xD1, 0x5F, 0xD0, 0x08, 0xA5, 0x46, 0xC8, 0xD1, 0x5F, 0xF0, 0x7D, 0x88, 0x18, 0xA5,
	0x5F, 0x69, 0x07, 0x90, 0xE1, 0xE8, 0xD0, 0xDC}

// MaxVarStats bounds the variables a profile tells apart (a program has at
// most about 1000 names); more are counted in VarsCut.
const MaxVarStats = 4096

// VarStat is what a profile counted for one variable: Name0 and Name1 are
// the two name bytes as BASIC keeps them (bit 7 marks type).
type VarStat struct {
	Name0, Name1 byte
	// Lookups is the number of searches for the name, and Cycles their CPU
	// time (the search loop only, interrupts left out). Scanned counts the
	// entries the searches looked at.
	Lookups, Cycles, Scanned uint64
	// Pos is the 0-based place of the variable in the table (the last
	// search's).
	Pos int
	// Created says a search did not find the variable and made it. A
	// variable that was only read while it did not exist (TI, ST, TI$ or a
	// name not yet assigned) is never created and has no place in the table
	// (Pos stays 0).
	Created bool
}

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
	// CountsCalls says the ROM has the known GOSUB too, so a span can start
	// at the entry of a SUB (LineSpan.FromEntry).
	CountsCalls bool
	afterGosub  bool
	// Running says a program line started and READY was not reached
	// since (known ROM only).
	Running bool
	// PCCycles and PCCount are the cycles and the executions of the
	// instruction at each address (the routine profile), counted from the
	// moment an autostart has put the program in memory (or from the start,
	// without one). The 7 cycles of an interrupt sequence go to
	// IntrCycles; banking is not told apart (RAM under a ROM counts at the
	// same address).
	PCCycles   [0x10000]uint64
	PCCount    [0x10000]uint64
	IntrCycles uint64
	// CountsVars says the BASIC ROM has the known PTRGET search loop, so
	// Vars is counted; Vars is keyed by the two name bytes.
	CountsVars bool
	Vars       map[uint16]*VarStat
	VarsCut    uint64 // searches of variables beyond MaxVarStats
	// the search that runs: its cycles and entries looked at, from its start
	varOn     bool
	varCycles uint64
	varScan   int
	varName   uint16
	// Span, when set, times the way from one BASIC line to another (known
	// ROM only, as it needs the line starts).
	Span *LineSpan
}

// LineSpan times the way from a start of BASIC line From to the next start
// of line To (From == To: from one start to the next) in cycles and in
// jiffies of the TI clock ($A0-$A2), without touching the program.
type LineSpan struct {
	From, To int
	// FromEntry starts the span only at a start of line From that a GOSUB
	// called (the entry of a SUB), not at the turns of a loop on that line.
	// Every call restarts it, so a recursive SUB is timed per innermost call.
	FromEntry bool
	Count     uint64
	// The cycles and jiffies of the closed spans.
	MinCycles, MaxCycles, SumCycles    uint64
	MinJiffies, MaxJiffies, SumJiffies uint64
	// Open says From was passed and To not reached since.
	Open    bool
	atCycle uint64
	atTI    uint32
}

// tiDay is where TI wraps round: 24 hours of jiffies.
const tiDay = 24 * 60 * 60 * 60

func (sp *LineSpan) pass(line int, now uint64, ti uint32, called bool) {
	if line == sp.To && sp.Open {
		c := now - sp.atCycle
		j := uint64(ti)
		if ti < sp.atTI {
			j += tiDay
		}
		j -= uint64(sp.atTI)
		if sp.Count == 0 || c < sp.MinCycles {
			sp.MinCycles = c
		}
		if sp.Count == 0 || j < sp.MinJiffies {
			sp.MinJiffies = j
		}
		sp.MaxCycles, sp.MaxJiffies = max(sp.MaxCycles, c), max(sp.MaxJiffies, j)
		sp.SumCycles += c
		sp.SumJiffies += j
		sp.Count++
		sp.Open = false
	}
	if line == sp.From && (!sp.FromEntry || called) {
		sp.Open, sp.atCycle, sp.atTI = true, now, ti
	}
}

// StartLineProfile starts a new BASIC line profile (dropping one that runs).
// It costs one check per instruction while it runs and nothing when off.
func (m *Machine) StartLineProfile() *LineProfile {
	p := &LineProfile{CountsStarts: m.basicHas(newsttStore-7, newsttCode[:]) && m.basicHas(readyEntry, basicReadyCode[:])}
	p.CountsVars = m.basicHas(ptrgetSearch, ptrgetCode[:]) && m.basicHas(ptrgetNew, []byte{0x68, 0x48}) && m.basicHas(ptrgetFound, []byte{0xA5, 0x5F})
	if p.CountsVars {
		p.Vars = map[uint16]*VarStat{}
	}
	p.CountsCalls = p.CountsStarts && m.basicHas(gosubEntry, gosubCode[:])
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

// lineTick adds the cycles of one step to the current line and the
// instruction; pc is the
// address of the instruction that ran, or of the trapped KERNAL entry (-1
// for an interrupt sequence).
func (m *Machine) lineTick(p *LineProfile, pc int, cycles uint64) {
	p.Elapsed += cycles
	if m.auto == nil {
		if pc >= 0 {
			p.PCCycles[pc] += cycles
			p.PCCount[pc]++
		} else {
			p.IntrCycles += cycles
		}
	}
	if p.CountsVars && pc >= 0 && m.rmap[0xA] == mBasic {
		m.varTick(p, pc, cycles)
	}
	lo, hi := m.ram[0x39], m.ram[0x3A]
	if p.CountsStarts && pc >= 0 && m.rmap[0xA] == mBasic {
		switch pc {
		case gosubEntry:
			p.afterGosub = true
		case newsttStore:
			called := p.afterGosub
			p.afterGosub = false
			p.Running = hi != 0xFF
			if p.Running {
				line := int(lo) | int(hi)<<8
				p.Starts[line]++
				if sp := p.Span; sp != nil {
					sp.pass(line, p.Elapsed, uint32(m.ram[0xA0])<<16|uint32(m.ram[0xA1])<<8|uint32(m.ram[0xA2]), called)
				}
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

// AutostartPending reports whether an autostart waits for the READY prompt
// (the program is not in memory yet).
func (m *Machine) AutostartPending() bool { return m.auto != nil }

// varTick follows a PTRGET search of the simple variable table: its
// instructions are added from the start to the exit, and the variable is
// booked when the search ends.
func (m *Machine) varTick(p *LineProfile, pc int, cycles uint64) {
	switch pc {
	case ptrgetSearch:
		p.varOn, p.varCycles, p.varScan = true, cycles, 0
		p.varName = uint16(m.ram[0x45])<<8 | uint16(m.ram[0x46])
		return
	case ptrgetCompare:
		if p.varOn {
			p.varScan++
		}
	case ptrgetFound, ptrgetNew:
		if !p.varOn {
			return
		}
		p.varOn = false
		v := p.Vars[p.varName]
		if v == nil {
			if len(p.Vars) >= MaxVarStats {
				p.VarsCut++
				return
			}
			v = &VarStat{Name0: byte(p.varName >> 8), Name1: byte(p.varName)}
			p.Vars[p.varName] = v
		}
		v.Lookups++
		v.Cycles += p.varCycles
		v.Scanned += uint64(p.varScan)
		if pc == ptrgetNew {
			// PLA has run: A is the low byte of the return address and the
			// high byte is on the stack. A search for a read (ISVAR, $AF2A)
			// that finds nothing makes no entry: BASIC returns a zero
			// constant (TI, ST, TI$ and every variable not yet assigned).
			c := m.cpu
			if c.A == 0x2A && m.ram[0x100+(int(c.SP)+1)&0xFF] == 0xAF {
				return
			}
			v.Pos, v.Created = p.varScan, true
		} else {
			v.Pos = p.varScan - 1
		}
		return
	}
	// only the search itself: an interrupt handler that runs inside it
	// (KERNAL or a raster IRQ) is not part of the lookup
	if p.varOn && pc >= ptrgetSearch && pc < ptrgetFound {
		p.varCycles += cycles
	}
}
