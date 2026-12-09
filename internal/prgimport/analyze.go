package prgimport

import (
	"sort"

	"pagezero/internal/m6502"
)

// Kinds of a byte of the program.
const (
	kData  byte = iota // not known to be code
	kStart             // the first byte of an instruction
	kBody              // a later byte of an instruction
)

// Kinds of label, as bits. A label is named after its strongest kind.
const (
	lSub   uint8 = 1 << iota // the target of a JSR
	lLoc                     // the target of a jump, a branch or a vector
	lData                    // referred to as data (absolute addressing, #<label)
	lEntry                   // where the program starts
)

// maxRounds bounds the passes that follow the entry points the vector
// heuristic finds.
const maxRounds = 6

// halfRef says that an immediate load is the low or the high byte of the
// address of a label: it is written as #<label or #>label.
type halfRef struct {
	target int  // offset of the label
	high   bool // #> instead of #<
}

// analysis is the result of walking the code of one program.
type analysis struct {
	load int    // address of data[0]
	data []byte // the bytes after the load address
	cpu  m6502.Variant
	tbl  *[256]m6502.Opcode

	kind   []byte          // per byte: kData, kStart, kBody
	labels map[int]uint8   // offset -> label kinds
	halves map[int]halfRef // offset of an immediate load -> the label it is half of
	seeds  []int           // offsets the walk still has to start from
	seen   map[int]bool    // offsets ever queued
	warns  map[string]*Warning
	order  []string // warning IDs in the order they first happened

	// refs counts the references from code to addresses outside the
	// program, by page (the high byte), above $8FFF; it feeds the guess of
	// the machine.
	refs map[uint16]int
}

// newAnalysis prepares the walk over data that loads at load.
func newAnalysis(load int, data []byte, cpu m6502.Variant) *analysis {
	return &analysis{
		load: load, data: data, cpu: cpu, tbl: m6502.TableFor(cpu),
		kind: make([]byte, len(data)), labels: map[int]uint8{}, halves: map[int]halfRef{},
		seen: map[int]bool{}, warns: map[string]*Warning{}, refs: map[uint16]int{},
	}
}

func (a *analysis) warn(id string, addr int) {
	w := a.warns[id]
	if w == nil {
		w = &Warning{ID: id, Addr: uint16(addr)}
		a.warns[id] = w
		a.order = append(a.order, id)
	}
	w.N++
}

// inRange reports whether an address is inside the program and gives its offset.
func (a *analysis) inRange(addr int) (int, bool) {
	off := addr - a.load
	return off, addr >= 0 && addr <= 0xFFFF && off >= 0 && off < len(a.data)
}

// addSeed queues a code start (an offset) and adds a label kind to it.
func (a *analysis) addSeed(off int, label uint8) {
	a.labels[off] |= label
	if !a.seen[off] {
		a.seen[off] = true
		a.seeds = append(a.seeds, off)
	}
}

// walk follows the code from every queued start. Everything the walk marks
// is code; nothing it does not reach is.
func (a *analysis) walk() {
	for len(a.seeds) > 0 {
		off := a.seeds[len(a.seeds)-1]
		a.seeds = a.seeds[:len(a.seeds)-1]
		a.run(off)
	}
}

// run decodes straight-line code from off until it ends.
func (a *analysis) run(off int) {
	for off >= 0 && off < len(a.data) {
		switch a.kind[off] {
		case kStart:
			return // walked before
		case kBody:
			a.warn("overlap", a.load+off) // a jump into the middle of an instruction
			return
		}
		op := a.tbl[a.data[off]]
		if op.Illegal || !a.cpu.Available(&op) { // undocumented opcodes stay data: assemblers differ on them
			a.warn("bad_opcode", a.load+off)
			return
		}
		size := op.Mode.Size()
		if off+size > len(a.data) {
			a.warn("cut_off", a.load+off)
			return
		}
		for i := 1; i < size; i++ {
			if a.kind[off+i] == kStart {
				a.warn("overlap", a.load+off)
				return
			}
		}
		a.kind[off] = kStart
		for i := 1; i < size; i++ {
			a.kind[off+i] = kBody
		}
		pc := a.load + off
		lo := 0
		if size > 1 {
			lo = int(a.data[off+1])
		}
		word := lo
		if size > 2 {
			word = lo | int(a.data[off+2])<<8
		}
		switch op.Mode {
		case m6502.Relative:
			a.follow(pc+2+int(int8(lo)), lLoc)
		case m6502.ZeroPageRelative:
			a.follow(pc+3+int(int8(word>>8)), lLoc)
		case m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY:
			if op.Mnemonic != "JMP" && op.Mnemonic != "JSR" {
				a.refData(word)
			}
		}
		switch op.Mnemonic {
		case "JSR":
			a.follow(word, lSub)
		case "JMP":
			if op.Mode == m6502.Absolute {
				a.follow(word, lLoc)
			} else {
				a.warn("unknown_jump", pc)
			}
			return
		case "BRA", "RTS", "RTI", "BRK", "STP":
			return
		}
		off += size
	}
}

// follow records the target of a jump or branch: a label and a place to
// walk. Targets outside the program are only counted.
func (a *analysis) follow(addr int, kind uint8) {
	a.count(addr)
	if off, ok := a.inRange(addr); ok {
		a.addSeed(off, kind)
	}
}

// refData records an absolute address an instruction reads or writes.
func (a *analysis) refData(addr int) {
	a.count(addr)
	if off, ok := a.inRange(addr); ok {
		a.labels[off] |= lData
	}
}

// count tallies references outside the program, for the machine guess.
func (a *analysis) count(addr int) {
	// $FF40 and up is the KERNAL's jump table, no chip.
	if addr < 0x9000 || addr >= 0xFF40 {
		return
	}
	if _, in := a.inRange(addr); !in {
		a.refs[uint16(addr)&0xFF00]++
	}
}

// instrs lists the offsets of the instructions in address order.
func (a *analysis) instrs() []int {
	var out []int
	for i, k := range a.kind {
		if k == kStart {
			out = append(out, i)
		}
	}
	return out
}

// vectors are the addresses whose contents the CPU or the KERNAL jumps to:
// the IRQ, BRK and NMI vectors in RAM and the hardware vectors.
var vectors = map[int]bool{0x0314: true, 0x0316: true, 0x0318: true, 0xFFFA: true, 0xFFFC: true, 0xFFFE: true}

// pairWindow is how many instructions may lie between the load of an
// address byte and the store of it.
const pairWindow = 8

// pairs looks for the instructions that put an address of the program into
// two consecutive bytes (LDA #<x / STA p / LDX #>x / STX p+1, with any of
// A, X and Y). It labels the address and notes the two immediate operands,
// which are then written as #<label and #>label. It returns the offsets
// stored into a vector (the IRQ vector, say): they are code the walk has
// not seen yet.
func (a *analysis) pairs() []int {
	type load struct {
		val   byte
		instr int // offset of the load
		index int // position in the instruction list
	}
	var regs [3]*load // the latest immediate load into A, X and Y
	stores := map[int]*load{}
	reg := func(m string) int {
		switch m {
		case "LDA", "STA":
			return 0
		case "LDX", "STX":
			return 1
		case "LDY", "STY":
			return 2
		}
		return -1
	}
	for idx, off := range a.instrs() {
		op := a.tbl[a.data[off]]
		r := reg(op.Mnemonic)
		switch {
		case r < 0:
			switch op.Mnemonic {
			case "JSR", "JMP", "RTS", "RTI", "BRA":
				regs = [3]*load{}
			case "TAX", "TXA", "TAY", "TYA", "PLA", "INX", "DEX", "INY", "DEY",
				"ADC", "SBC", "AND", "ORA", "EOR", "ASL", "LSR", "ROL", "ROR", "CMP", "CPX", "CPY", "INC", "DEC":
				regs = [3]*load{}
			}
		case op.Mnemonic[0] == 'L':
			regs[r] = nil
			if op.Mode == m6502.Immediate {
				regs[r] = &load{val: a.data[off+1], instr: off, index: idx}
			}
		default: // a store
			l := regs[r]
			if l == nil || idx-l.index > pairWindow {
				continue
			}
			addr := -1
			switch op.Mode {
			case m6502.Absolute:
				addr = int(a.data[off+1]) | int(a.data[off+2])<<8
			case m6502.ZeroPage:
				addr = int(a.data[off+1])
			}
			if addr >= 0 && stores[addr] == nil {
				stores[addr] = l
			}
		}
	}
	keys := make([]int, 0, len(stores))
	for p := range stores {
		keys = append(keys, p)
	}
	sort.Ints(keys)
	var fresh []int
	for _, p := range keys {
		l, h := stores[p], stores[p+1]
		if h == nil || l.instr == h.instr {
			continue
		}
		off, ok := a.inRange(int(l.val) | int(h.val)<<8)
		if !ok {
			continue
		}
		a.halves[l.instr] = halfRef{target: off}
		a.halves[h.instr] = halfRef{target: off, high: true}
		if vectors[p] {
			if !a.seen[off] {
				fresh = append(fresh, off)
			}
		} else {
			a.labels[off] |= lData
		}
	}
	return fresh
}

// discover runs the walk from the given code starts, then again from the
// vectors the code installs, until nothing new turns up.
func (a *analysis) discover(starts []int, kind uint8) {
	for _, off := range starts {
		a.addSeed(off, kind)
	}
	a.walk()
	for round := 0; round < maxRounds; round++ {
		fresh := a.pairs()
		if len(fresh) == 0 {
			return
		}
		for _, off := range fresh {
			a.addSeed(off, lLoc)
		}
		a.walk()
	}
}
