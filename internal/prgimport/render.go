package prgimport

import (
	"fmt"
	"strings"

	"pagezero/internal/m6502"
)

// syntax is how one assembler spells the directives the source uses.
type syntax struct {
	byteDir, textDir, fillDir string
	// accumulator is the operand of an instruction on the accumulator: ACME
	// takes none (INC and DEC included), 64tass wants "a".
	accumulator string
	include     func(file string) string
	cpu         func(cpu string) string
}

var (
	acmeSyntax = syntax{
		byteDir: "!byte", textDir: "!text", fillDir: "!fill",
		include: func(f string) string { return fmt.Sprintf("!source %q", f) },
		cpu:     func(c string) string { return "!cpu " + c },
	}
	tassSyntax = syntax{
		accumulator: "a", byteDir: ".byte", textDir: "", fillDir: ".fill", // 64tass maps text through its encoding: bytes instead
		include: func(f string) string { return fmt.Sprintf(".include %q", f) },
		cpu:     func(c string) string { return fmt.Sprintf(".cpu %q", c) },
	}
)

// Limits of the data the source writes.
const (
	bytesPerRow = 8
	minTextRun  = 4  // printable characters before a run is written as text
	minFillRun  = 8  // equal bytes before a run is written as a fill
	maxTextRow  = 32 // characters in one text line
)

// renderer writes the assembler source of an analysed program.
type renderer struct {
	a      *analysis
	syn    syntax
	nm     *namer
	names  map[int]string // offset -> label name
	b      strings.Builder
	stats  Stats
	rawIns int // instructions written as bytes
}

// labelName names a label after its strongest kind.
func labelName(kinds uint8, addr int) string {
	switch {
	case kinds&lEntry != 0:
		return "start"
	case kinds&lSub != 0:
		return fmt.Sprintf("sub_%04x", addr)
	case kinds&lLoc != 0:
		return fmt.Sprintf("loc_%04x", addr)
	}
	return fmt.Sprintf("data_%04x", addr)
}

// boundary says whether a label can sit at offset off: not inside an
// instruction.
func (r *renderer) boundary(off int) bool { return r.a.kind[off] != kBody }

func (r *renderer) line(format string, args ...any) {
	fmt.Fprintf(&r.b, format, args...)
	r.b.WriteByte('\n')
}

func hex2(v int) string { return fmt.Sprintf("$%02x", v&0xFF) }
func hex4(v int) string { return fmt.Sprintf("$%04x", v&0xFFFF) }

// target writes an address operand: the label of a place in the program, the
// name of a documented address outside it, or the number.
func (r *renderer) target(addr int, zp bool) string {
	if off, ok := r.a.inRange(addr); ok && !zp {
		if n, ok := r.names[off]; ok {
			return n
		}
		return hex4(addr)
	}
	if _, ok := r.a.inRange(addr); !ok && addr >= 0 && addr <= 0xFFFF {
		if expr, _, ok := r.nm.name(uint16(addr)); ok {
			return expr
		}
	}
	if zp {
		return hex2(addr)
	}
	return hex4(addr)
}

// branch writes the target of a branch: a label or the number (never a
// name of the documentation; the offset is what counts).
func (r *renderer) branch(addr int) string {
	addr &= 0xFFFF
	if off, ok := r.a.inRange(addr); ok {
		if n, ok := r.names[off]; ok {
			return n
		}
	}
	return hex4(addr)
}

// instr writes the instruction at off, or bytes with the instruction in a
// comment when an assembler would encode it differently.
func (r *renderer) instr(off int) {
	a := r.a
	op := a.tbl[a.data[off]]
	size := op.Mode.Size()
	pc := a.load + off
	lo, word := 0, 0
	if size > 1 {
		lo, word = int(a.data[off+1]), int(a.data[off+1])
	}
	if size > 2 {
		word |= int(a.data[off+2]) << 8
	}
	mn := strings.ToLower(op.Mnemonic)
	var operand string
	raw := false
	switch op.Mode {
	case m6502.Implied:
	case m6502.Accumulator:
		operand = r.syn.accumulator
	case m6502.Immediate:
		operand = "#" + hex2(lo)
		if h, ok := a.halves[off]; ok {
			if n, ok := r.names[h.target]; ok {
				operand = "#<" + n
				if h.high {
					operand = "#>" + n
				}
			}
		}
	case m6502.ZeroPage:
		operand = r.target(lo, true)
	case m6502.ZeroPageX:
		operand = r.target(lo, true) + ",x"
	case m6502.ZeroPageY:
		operand = r.target(lo, true) + ",y"
	case m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY:
		// An assembler picks the short form for an address below $100
		// when the instruction has one: the bytes say what was meant.
		if word < 0x100 && mn != "jmp" && mn != "jsr" {
			raw = true
		}
		operand = r.target(word, false)
		switch op.Mode {
		case m6502.AbsoluteX:
			operand += ",x"
		case m6502.AbsoluteY:
			operand += ",y"
		}
	case m6502.Indirect:
		operand = "(" + r.target(word, false) + ")"
	case m6502.IndirectAbsX:
		operand = "(" + r.target(word, false) + ",x)"
	case m6502.IndirectX:
		operand = "(" + r.target(lo, true) + ",x)"
	case m6502.IndirectY:
		operand = "(" + r.target(lo, true) + "),y"
	case m6502.IndirectZP:
		operand = "(" + r.target(lo, true) + ")"
	case m6502.Relative:
		operand = r.branch(pc + 2 + int(int8(lo)))
	case m6502.ZeroPageRelative:
		operand = r.target(lo, true) + "," + r.branch(pc+3+int(int8(word>>8)))
	default:
		raw = true
	}
	text := mn
	if operand != "" {
		text += " " + operand
	}
	if raw {
		r.rawIns++
		var bs []string
		for i := 0; i < size; i++ {
			bs = append(bs, fmt.Sprintf("$%02x", a.data[off+i]))
		}
		r.line("        %s %s    ; %s", r.syn.byteDir, strings.Join(bs, ","), strings.TrimSpace(mn+" "+operandRaw(op, lo, word)))
		return
	}
	r.line("        %s", text)
}

// operandRaw is the plain-number operand of an instruction, for a comment.
func operandRaw(op m6502.Opcode, lo, word int) string {
	switch op.Mode {
	case m6502.Absolute:
		return hex4(word)
	case m6502.AbsoluteX:
		return hex4(word) + ",x"
	case m6502.AbsoluteY:
		return hex4(word) + ",y"
	}
	return ""
}

// printable says whether a byte is written inside a text string: the ASCII
// characters that mean the same in PETSCII and in every assembler's string.
func printable(b byte) bool { return b >= 0x20 && b <= 0x7E && b != '"' && b != '\\' }

// data writes data[from:to] as bytes, text and fills.
func (r *renderer) data(from, to int) {
	d := r.a.data
	i := from
	var row []string
	flush := func() {
		if len(row) > 0 {
			r.line("        %s %s", r.syn.byteDir, strings.Join(row, ","))
			row = row[:0]
		}
	}
	for i < to {
		// A run of equal bytes.
		j := i
		for j < to && d[j] == d[i] {
			j++
		}
		if j-i >= minFillRun {
			flush()
			r.line("        %s %d, %s", r.syn.fillDir, j-i, hex2(int(d[i])))
			i = j
			continue
		}
		// A run of printable characters.
		j = i
		for j < to && printable(d[j]) {
			j++
		}
		if j-i >= minTextRun && r.syn.textDir != "" {
			flush()
			for k := i; k < j; k += maxTextRow {
				e := min(k+maxTextRow, j)
				r.line("        %s \"%s\"", r.syn.textDir, d[k:e])
			}
			r.stats.TextBytes += j - i
			i = j
			continue
		}
		row = append(row, hex2(int(d[i])))
		i++
		if len(row) == bytesPerRow {
			flush()
		}
	}
	flush()
}

// body writes the labels, the instructions and the data of the program.
func (r *renderer) body() {
	a := r.a
	for off := 0; off < len(a.data); {
		if n, ok := r.names[off]; ok {
			if a.labels[off]&(lSub|lEntry) != 0 {
				r.b.WriteByte('\n')
			}
			r.line("%s", n)
		}
		if a.kind[off] == kStart {
			op := a.tbl[a.data[off]]
			r.instr(off)
			r.stats.Instructions++
			r.stats.CodeBytes += op.Mode.Size()
			off += op.Mode.Size()
			continue
		}
		end := off + 1
		for end < len(a.data) && a.kind[end] == kData {
			if _, ok := r.names[end]; ok {
				break
			}
			end++
		}
		r.data(off, end)
		r.stats.DataBytes += end - off
		off = end
	}
}
