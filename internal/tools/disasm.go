package tools

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"pagezero/internal/gfx/source"
	"pagezero/internal/m6502"
	"pagezero/internal/machine"
)

// MaxPRG is the largest program the disassembler reads: the C64's memory.
const MaxPRG = 0x10000 + 2

// ErrNotPRG is returned for data too short to be a program file.
var ErrNotPRG = errors.New("not a program file: it has no load address")

// MarkKind says what a byte is, by the user's mark.
type MarkKind uint8

// The marks. MarkAuto leaves it to the disassembler.
const (
	MarkAuto MarkKind = iota
	MarkData
	MarkCode
)

// Marks are the code and data marks the user set on the bytes of a program.
type Marks struct {
	state []MarkKind // per byte after the load address
}

// NewMarks returns marks for a program of n bytes (without the load address).
func NewMarks(n int) *Marks { return &Marks{state: make([]MarkKind, max(n, 0))} }

// Set marks the addresses [from, to) of a program loaded at load.
func (m *Marks) Set(load, from, to int, k MarkKind) {
	for a := max(from, load); a < to && a-load < len(m.state); a++ {
		m.state[a-load] = k
	}
}

// Get returns the mark of an address.
func (m *Marks) Get(load, addr int) MarkKind {
	if m == nil || addr < load || addr-load >= len(m.state) {
		return MarkAuto
	}
	return m.state[addr-load]
}

// LineKind is what a listing line is.
type LineKind uint8

// The kinds of line.
const (
	LineCode LineKind = iota
	LineData
	// LineIllegal is an undocumented opcode, shown as an instruction and
	// exported as data bytes (assemblers disagree on their names).
	LineIllegal
)

// Line is one line of a disassembly: an instruction or a run of data bytes.
type Line struct {
	Addr  int
	Off   int // offset in the program, after the load address
	Size  int
	Kind  LineKind
	Op    m6502.Opcode
	Value int // operand (8 or 16 bits)
	// Target is the address the operand refers to, or -1.
	Target int
	// Auto says the line is data because of the BASIC stub detection, not a
	// mark.
	Auto bool
}

// Listing is a disassembled program.
type Listing struct {
	Load  int
	Mem   []byte // the program after the load address
	Lines []Line
	// Labels names the addresses that code refers to, for the lines that
	// start there.
	Labels map[int]string
	// CPU is the processor the bytes are read for (the zero value is the
	// NMOS 6502).
	CPU m6502.Variant
}

// basicEnd finds the end of the BASIC program at the start of a program
// loaded at $0801: the address after the last line's terminator and the
// $0000 link. It returns 0 for a program without one.
func basicEnd(mem []byte) int {
	off := 0
	for range 4096 {
		if off+2 > len(mem) {
			return 0
		}
		link := int(mem[off]) | int(mem[off+1])<<8
		if link == 0 {
			return off + 2
		}
		// A line: link, number (2), text, 0.
		i := off + 4
		for i < len(mem) && mem[i] != 0 {
			i++
		}
		if i >= len(mem) || i-off > 260 {
			return 0
		}
		off = i + 1
	}
	return 0
}

// Disassemble reads a program file (load address, then the bytes). Marks may
// be nil. The BASIC program at the start of a $0801 program is data unless a
// code mark says otherwise.
func Disassemble(prg []byte, marks *Marks) (*Listing, error) {
	return DisassembleCPU(m6502.NMOS6502, prg, marks)
}

// DisassembleCPU is Disassemble for a CPU variant: the opcodes of the 65C02
// (Commander X16) are its own, with their cycles and addressing modes.
func DisassembleCPU(cpu m6502.Variant, prg []byte, marks *Marks) (*Listing, error) {
	if len(prg) < 2 {
		return nil, ErrNotPRG
	}
	if len(prg) > MaxPRG {
		prg = prg[:MaxPRG]
	}
	l := &Listing{Load: int(prg[0]) | int(prg[1])<<8, Mem: prg[2:], CPU: cpu}
	if l.Load+len(l.Mem) > 0x10000 {
		l.Mem = l.Mem[:0x10000-l.Load]
	}
	n := len(l.Mem)
	data := make([]bool, n)
	auto := make([]bool, n)
	if l.Load == int(machine.Default().BasicStart) { // a BASIC stub (SYS) in front of the code
		for i := range basicEnd(l.Mem) {
			data[i], auto[i] = true, true
		}
	}
	for i := range n {
		switch marks.Get(l.Load, l.Load+i) {
		case MarkData:
			data[i], auto[i] = true, false
		case MarkCode:
			data[i], auto[i] = false, false
		}
	}
	l.build(data, auto, nil)
	targets := map[int]bool{}
	for _, ln := range l.Lines {
		if ln.Target >= 0 && ln.Target >= l.Load && ln.Target < l.Load+n {
			targets[ln.Target] = true
		}
	}
	l.build(data, auto, targets) // data runs now break at the labels
	l.Labels = map[int]string{}
	starts := make([]int, len(l.Lines))
	for i, ln := range l.Lines {
		starts[i] = ln.Addr
	}
	for t := range targets {
		i := sort.SearchInts(starts, t)
		if i < len(starts) && starts[i] == t {
			l.Labels[t] = labelName(t)
		} else if i > 0 {
			l.Labels[starts[i-1]] = labelName(starts[i-1])
		}
	}
	return l, nil
}

func labelName(addr int) string { return "L" + hexDigits(addr, 4, "") }

func (l *Listing) build(data, auto []bool, breaks map[int]bool) {
	n := len(l.Mem)
	l.Lines = l.Lines[:0]
	for off := 0; off < n; {
		addr := l.Load + off
		ln := Line{Addr: addr, Off: off, Target: -1}
		if !data[off] {
			op, _ := m6502.DecodeCPU(l.CPU, l.Mem[off:]) // 45GS02 prefixes count as part of the instruction
			size := int(op.Size)
			ok := off+size <= n
			for k := 1; ok && k < size; k++ {
				ok = !data[off+k]
			}
			if ok {
				ln.Size, ln.Op, ln.Kind = size, op, LineCode
				if op.Illegal || op.Jam {
					ln.Kind = LineIllegal
				}
				pre := len(m6502.PrefixBytes(op.Prefix))
				switch size - pre {
				case 2:
					ln.Value = int(l.Mem[off+pre+1])
				case 3:
					ln.Value = int(l.Mem[off+pre+1]) | int(l.Mem[off+pre+2])<<8
				}
				ln.Target = target(op.Mode, ln.Value, addr)
				l.Lines = append(l.Lines, ln)
				off += size
				continue
			}
			// An instruction that does not fit: one data byte, then go on.
			ln.Kind, ln.Size = LineData, 1
			l.Lines = append(l.Lines, ln)
			off++
			continue
		}
		ln.Kind, ln.Auto = LineData, auto[off]
		size := 1
		for size < 8 && off+size < n && data[off+size] && auto[off+size] == ln.Auto && !breaks[addr+size] {
			size++
		}
		ln.Size = size
		l.Lines = append(l.Lines, ln)
		off += size
	}
}

func target(m m6502.Mode, v, addr int) int {
	switch m {
	case m6502.ZeroPage, m6502.ZeroPageX, m6502.ZeroPageY, m6502.IndirectX, m6502.IndirectY,
		m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY, m6502.Indirect, m6502.IndirectZP, m6502.IndirectAbsX:
		return v
	case m6502.Relative:
		return (addr + 2 + int(int8(v))) & 0xFFFF
	case m6502.ZeroPageRelative: // BBR0 zp,label: the branch is the second operand byte
		return (addr + 3 + int(int8(v>>8))) & 0xFFFF
	case m6502.RelativeWord: // the 45GS02's 16-bit branches
		return (addr + 2 + v) & 0xFFFF
	case m6502.IndirectZPZ:
		return v
	}
	return -1
}

// Bytes returns the bytes of a line.
func (l *Listing) Bytes(ln Line) []byte { return l.Mem[ln.Off : ln.Off+ln.Size] }

// Text is the line as the disassembly view shows it, in a neutral syntax.
func (l *Listing) Text(ln Line) string {
	if ln.Kind == LineData {
		return renderData(source.ACME, l.Bytes(ln))
	}
	return l.render(source.ACME, ln, false)
}

// hasZeroPage tells whether a mnemonic has a zero page form for a mode, so
// that an absolute operand below $100 must be forced to stay absolute.
var hasZP = [...]map[string][2]bool{hasZPOf(m6502.NMOS6502), hasZPOf(m6502.CMOS65C02), hasZPOf(m6502.W65C02), hasZPOf(m6502.M45GS02)}

func hasZPOf(cpu m6502.Variant) map[string][2]bool {
	m := map[string][2]bool{}
	for _, o := range m6502.TableFor(cpu) {
		v := m[o.Mnemonic]
		switch o.Mode {
		case m6502.ZeroPage:
			v[0] = true
		case m6502.ZeroPageX:
			v[1] = true
		}
		m[o.Mnemonic] = v
	}
	return m
}

func (l *Listing) operandName(v int, zp bool) string {
	if zp {
		return hexDigits(v, 2, "$")
	}
	if v >= 0x100 && v >= l.Load && v < l.Load+len(l.Mem) {
		if name, ok := l.Labels[v]; ok {
			return name
		}
		// Inside a line: the label of the line plus the distance.
		i := sort.Search(len(l.Lines), func(i int) bool { return l.Lines[i].Addr > v }) - 1
		if i >= 0 {
			if name, ok := l.Labels[l.Lines[i].Addr]; ok {
				return name + "+" + strconv.Itoa(v-l.Lines[i].Addr)
			}
		}
	}
	return hexDigits(v, 4, "$")
}

// render writes an instruction in a dialect. With export set, an absolute
// operand below $100 is written so that the assembler keeps the absolute
// mode.
func (l *Listing) render(d source.Dialect, ln Line, export bool) string {
	op := ln.Op
	mn := strings.ToLower(op.Mnemonic)
	force := false
	var a string
	switch op.Mode {
	case m6502.Implied, m6502.Accumulator:
		return mn
	case m6502.Immediate:
		a = "#" + hexDigits(ln.Value, 2, "$")
	case m6502.ZeroPage:
		a = hexDigits(ln.Value, 2, "$")
	case m6502.ZeroPageX:
		a = hexDigits(ln.Value, 2, "$") + ",x"
	case m6502.ZeroPageY:
		a = hexDigits(ln.Value, 2, "$") + ",y"
	case m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY:
		a = l.operandName(ln.Value, false)
		suffix := map[m6502.Mode]string{m6502.Absolute: "", m6502.AbsoluteX: ",x", m6502.AbsoluteY: ",y"}[op.Mode]
		a += suffix
		zp := hasZP[min(int(l.CPU), len(hasZP)-1)][op.Mnemonic]
		switch op.Mode {
		case m6502.Absolute:
			force = zp[0]
		case m6502.AbsoluteX:
			force = zp[1]
		case m6502.AbsoluteY:
			// LDX abs,Y has a zero page,Y form; the table only records
			// ZeroPageY for LDX, STX (and the illegal ones).
			force = op.Mnemonic == "LDX"
		}
		force = force && ln.Value < 0x100 && export
	case m6502.Indirect:
		a = "(" + l.operandName(ln.Value, false) + ")"
	case m6502.IndirectX:
		a = "(" + hexDigits(ln.Value, 2, "$") + ",x)"
	case m6502.IndirectY:
		a = "(" + hexDigits(ln.Value, 2, "$") + "),y"
	case m6502.Relative:
		a = l.operandName(ln.Target, false)
	case m6502.IndirectZP:
		a = "(" + hexDigits(ln.Value, 2, "$") + ")"
	case m6502.IndirectAbsX:
		a = "(" + l.operandName(ln.Value, false) + ",x)"
	case m6502.ZeroPageRelative:
		a = hexDigits(ln.Value&0xFF, 2, "$") + "," + l.operandName(ln.Target, false)
	case m6502.IndirectZPZ:
		a = "(" + hexDigits(ln.Value, 2, "$") + "),z"
	case m6502.StackIndirectY:
		a = "(" + hexDigits(ln.Value, 2, "$") + ",sp),y"
	case m6502.RelativeWord:
		a = l.operandName(ln.Target, false)
	case m6502.ImmediateWord:
		a = "#" + hexDigits(ln.Value, 4, "$")
	case m6502.FlatIndirectZ:
		a = "[" + hexDigits(ln.Value, 2, "$") + "],z"
	case m6502.FlatIndirect:
		a = "[" + hexDigits(ln.Value, 2, "$") + "]"
	}
	if force {
		switch d {
		case source.Tass64:
			return mn + " @w " + a
		case source.KickAss:
			return mn + ".abs " + a
		case source.CA65:
			return mn + " a:" + a
		case source.DASM:
			return mn + ".w " + a
		default:
			return mn + "+2 " + a
		}
	}
	return mn + " " + a
}

func renderData(d source.Dialect, b []byte) string {
	var sb strings.Builder
	sb.WriteString(asmDirective(d, false))
	sb.WriteByte(' ')
	for i, c := range b {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(hexDigits(int(c), 2, "$"))
	}
	return sb.String()
}

// ExportOpts are the settings of ExportSource.
type ExportOpts struct {
	// Dialect is the assembler to write for; anything else than an
	// assembler is written as ACME.
	Dialect source.Dialect
	// Name is the program's name for the header comment.
	Name string
}

// ExportSource writes the listing as assembler source that assembles to the
// same bytes. Undocumented opcodes become data bytes with a comment, an
// absolute operand below $100 is forced to the absolute form, and a branch
// or jump into the program gets a label. The origin is the load address.
func (l *Listing) ExportSource(o ExportOpts) string {
	d := o.Dialect
	if !d.IsAsm() || d == "" {
		d = source.ACME
	}
	cm := ";"
	if d == source.KickAss {
		cm = "//"
	}
	var b strings.Builder
	b.WriteString(cm + " Disassembly of " + Name(o.Name) + " (" + strconv.Itoa(len(l.Mem)) + " bytes)\n")
	switch d {
	case source.CA65:
		if l.CPU != m6502.NMOS6502 {
			b.WriteString("        .pc02\n")
		}
		b.WriteString("        .org " + hexDigits(l.Load, 4, "$") + "\n")
	case source.DASM:
		b.WriteString("        processor " + l.CPU.String() + "\n")
		b.WriteString("        org " + hexDigits(l.Load, 4, "$") + "\n")
	default:
		if l.CPU != m6502.NMOS6502 {
			switch d {
			case source.Tass64:
				b.WriteString("        .cpu \"" + l.CPU.String() + "\"\n")
			case source.KickAss:
				b.WriteString("        .cpu _" + l.CPU.String() + "\n")
			default:
				b.WriteString("        !cpu " + l.CPU.String() + "\n")
			}
		}
		b.WriteString("* = " + hexDigits(l.Load, 4, "$") + "\n")
	}
	for _, ln := range l.Lines {
		if name, ok := l.Labels[ln.Addr]; ok {
			b.WriteString(asmLabel(d, name) + "\n")
		}
		b.WriteString("        ")
		comment := ""
		switch ln.Kind {
		case LineData:
			b.WriteString(renderData(d, l.Bytes(ln)))
		case LineIllegal:
			b.WriteString(renderData(d, l.Bytes(ln)))
			comment = l.render(d, ln, false)
		default:
			b.WriteString(l.render(d, ln, true))
		}
		if comment != "" {
			b.WriteString(" " + cm + " " + comment)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
