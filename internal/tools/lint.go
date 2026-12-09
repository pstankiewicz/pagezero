package tools

import (
	"strconv"

	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

// Message IDs of the findings. The window turns each into text in the user's
// language; Finding.Args are the values ({{.Arg1}} ...) of that text.
const (
	// LintBranchPage: a taken branch across a page. Args: target, cycles.
	LintBranchPage = "lint_branch_page"
	// LintIndexPage: an indexed load whose table is not page aligned.
	// Args: instruction, base cycles, cycles when it crosses.
	LintIndexPage = "lint_index_page"
	// LintSlowMode: a slow addressing mode. Args: instruction, cycles.
	LintSlowMode = "lint_slow_mode"
	// LintRMWIndexed: read-modify-write with an index (7 cycles). Args:
	// instruction.
	LintRMWIndexed = "lint_rmw_indexed"
	// LintTailCall: JSR followed by RTS. Args: target, cycles saved.
	LintTailCall = "lint_tail_call"
	// LintInline: a JSR to a routine so short it could be inlined. Args:
	// routine, bytes of the body, cycles saved.
	LintInline = "lint_inline"
)

// MaxFindings bounds the result of Lint.
const MaxFindings = 500

// Finding is one hint of the performance lint.
type Finding struct {
	File    string
	Line    int
	Col     int
	Warning bool // else info
	Code    string
	Args    []string
	// Text is an English text of the finding, for tests and logs.
	Text string
}

type lintCtx struct {
	cpu    m6502.Variant
	items  []litem
	byAddr map[int]int // address -> index of the first instruction there
	labels map[int]string
	hot    []bool
	seen   map[string]bool
	out    []Finding
}

// Lint looks for slow code in an assembled program. It reports, inside loops
// (a backward branch or jump) and raster interrupt code (from the label
// before an acknowledge of $D019 to the next RTI): taken branches across a
// page, indexed loads from a table that is not page aligned, the slow
// (zp,X) and (zp),Y modes and indexed read-modify-write instructions, and
// very short routines called with JSR that could be inlined. Everywhere it
// reports JSR followed by RTS, which a JMP does in a fraction of the time.
func Lint(r *zpasm.Result) []Finding { return LintCPU(m6502.NMOS6502, r) }

// LintCPU is Lint for a CPU variant: the opcodes of the program are read from
// the matrix and the cycle counts of that CPU (65C02 on the Commander X16).
func LintCPU(cpu m6502.Variant, r *zpasm.Result) []Finding {
	var items []litem
	for _, it := range r.Items {
		if it.Kind == zpasm.ItemInstr && len(it.Bytes) > 0 {
			items = append(items, litem{File: it.File, Line: it.Line, Col: it.Col, Addr: it.Addr, Bytes: it.Bytes, Opcode: it.Opcode})
		}
	}
	labels := map[int]string{}
	for _, l := range r.Labels {
		if l.Addr && !l.Local {
			if _, ok := labels[int(l.Value)]; !ok {
				labels[int(l.Value)] = l.Name
			}
		}
	}
	return lintItems(cpu, items, labels)
}

// litem is an instruction with its place in the source, whatever tool made it.
type litem struct {
	File      string
	Line, Col int
	Addr      int
	Bytes     []byte
	Opcode    byte
}

func lintItems(cpu m6502.Variant, items []litem, labels map[int]string) []Finding {
	c := &lintCtx{cpu: cpu, items: items, byAddr: map[int]int{}, labels: labels, seen: map[string]bool{}}
	for i, it := range c.items {
		if _, ok := c.byAddr[it.Addr]; !ok {
			c.byAddr[it.Addr] = i
		}
	}
	c.markHot()
	for i := range c.items {
		if len(c.out) >= MaxFindings {
			break
		}
		c.check(i)
	}
	return c.out
}

// op is the description of an opcode on the program's CPU.
func (c *lintCtx) op(code byte) m6502.Opcode { return m6502.TableFor(c.cpu)[code] }

func (c *lintCtx) name(addr int) string {
	if n, ok := c.labels[addr]; ok {
		return n
	}
	return hexDigits(addr&0xFFFF, 4, "$")
}

// jumpTarget returns where a branch or JMP goes.
func (c *lintCtx) jumpTarget(it litem) (int, bool) {
	op := c.op(it.Opcode)
	switch {
	case op.Mode == m6502.Relative && len(it.Bytes) == 2:
		return (it.Addr + 2 + int(int8(it.Bytes[1]))) & 0xFFFF, true
	case it.Opcode == 0x4C && len(it.Bytes) == 3:
		return int(it.Bytes[1]) | int(it.Bytes[2])<<8, true
	}
	return 0, false
}

func (c *lintCtx) markHot() {
	c.hot = make([]bool, len(c.items))
	loops := 0
	for i, it := range c.items {
		t, ok := c.jumpTarget(it)
		if !ok || t > it.Addr || loops >= 4096 {
			continue
		}
		j, ok := c.byAddr[t]
		if !ok || j > i || it.File != c.items[j].File {
			continue
		}
		loops++
		for k := j; k <= i; k++ {
			c.hot[k] = true
		}
	}
	// Raster code: the instruction that acknowledges the interrupt.
	for i, it := range c.items {
		if !c.acksRaster(it) {
			continue
		}
		start := i
		for k := i; k >= 0 && i-k < 200; k-- {
			start = k
			if _, ok := c.labels[c.items[k].Addr]; ok {
				break
			}
		}
		for k := start; k < len(c.items) && k-i < 400; k++ {
			c.hot[k] = true
			if c.items[k].Opcode == 0x40 { // RTI
				break
			}
		}
	}
}

// acksRaster: a write of $D019 (the VIC interrupt flags).
func (c *lintCtx) acksRaster(it litem) bool {
	if len(it.Bytes) != 3 {
		return false
	}
	if int(it.Bytes[1])|int(it.Bytes[2])<<8 != 0xD019 {
		return false
	}
	switch c.op(it.Opcode).Mnemonic {
	case "STA", "STX", "STY", "INC", "DEC", "LSR", "ASL", "ROL", "ROR":
		return true
	}
	return false
}

func (c *lintCtx) add(it litem, warn bool, code, text string, args ...string) {
	key := it.File + ":" + strconv.Itoa(it.Line) + ":" + code
	if c.seen[key] || len(c.out) >= MaxFindings {
		return
	}
	c.seen[key] = true
	c.out = append(c.out, Finding{File: it.File, Line: it.Line, Col: it.Col, Warning: warn, Code: code, Args: args, Text: text})
}

func (c *lintCtx) instr(it litem) string {
	op := c.op(it.Opcode)
	s := op.Mnemonic
	switch len(it.Bytes) {
	case 2:
		s += " " + hexDigits(int(it.Bytes[1]), 2, "$")
	case 3:
		s += " " + hexDigits(int(it.Bytes[1])|int(it.Bytes[2])<<8, 4, "$")
	}
	switch op.Mode {
	case m6502.AbsoluteX, m6502.ZeroPageX:
		s += ",X"
	case m6502.AbsoluteY, m6502.ZeroPageY:
		s += ",Y"
	case m6502.IndirectX:
		s = op.Mnemonic + " (" + hexDigits(int(it.Bytes[1]), 2, "$") + ",X)"
	case m6502.IndirectY:
		s = op.Mnemonic + " (" + hexDigits(int(it.Bytes[1]), 2, "$") + "),Y"
	}
	return s
}

func isRMW(m string) bool {
	switch m {
	case "INC", "DEC", "ASL", "LSR", "ROL", "ROR":
		return true
	}
	return false
}

func (c *lintCtx) check(i int) {
	it := c.items[i]
	op := c.op(it.Opcode)
	if op.Illegal || op.Jam {
		return
	}
	// JSR followed by RTS, anywhere.
	if op.Mnemonic == "JSR" && len(it.Bytes) == 3 && i+1 < len(c.items) {
		n := c.items[i+1]
		if n.Opcode == 0x60 && n.Addr == it.Addr+3 {
			t := int(it.Bytes[1]) | int(it.Bytes[2])<<8
			c.add(it, false, LintTailCall, "JSR "+c.name(t)+" followed by RTS: JMP does it in 3 cycles instead of 12",
				c.name(t), "9")
		}
	}
	if !c.hot[i] {
		return
	}
	switch {
	case op.Mode == m6502.Relative: // BRA too: always taken
		if t, ok := c.jumpTarget(it); ok && t>>8 != (it.Addr+2)>>8 {
			c.add(it, true, LintBranchPage, "branch to "+c.name(t)+" crosses a page: 4 cycles when taken instead of 3",
				c.name(t), "4")
		}
	case op.Extra == m6502.ExtraPage && (op.Mode == m6502.AbsoluteX || op.Mode == m6502.AbsoluteY) && len(it.Bytes) == 3:
		if it.Bytes[1] != 0 { // a table at $xx00 cannot cross with an 8-bit index
			c.add(it, true, LintIndexPage, c.instr(it)+": "+strconv.Itoa(int(op.Cycles))+" cycles, one more when the index crosses a page; align the table to a page",
				c.instr(it), strconv.Itoa(int(op.Cycles)), strconv.Itoa(int(op.Cycles)+1))
		}
	}
	switch {
	case op.Mode == m6502.IndirectX:
		c.add(it, false, LintSlowMode, c.instr(it)+" takes "+strconv.Itoa(int(op.Cycles))+" cycles; use an absolute or zero page address",
			c.instr(it), strconv.Itoa(int(op.Cycles)))
	case op.Mode == m6502.IndirectY && op.Extra == m6502.ExtraPage:
		c.add(it, false, LintSlowMode, c.instr(it)+" takes "+strconv.Itoa(int(op.Cycles))+"+ cycles; an absolute,Y table is 1 cycle faster",
			c.instr(it), strconv.Itoa(int(op.Cycles)))
	case c.cpu == m6502.NMOS6502 && isRMW(op.Mnemonic) && op.Mode == m6502.AbsoluteX: // 7 cycles on the NMOS 6502 only
		c.add(it, false, LintRMWIndexed, c.instr(it)+" takes 7 cycles; zero page,X takes 6",
			c.instr(it))
	}
	// A routine that is short enough to inline.
	if op.Mnemonic == "JSR" && len(it.Bytes) == 3 {
		t := int(it.Bytes[1]) | int(it.Bytes[2])<<8
		j, ok := c.byAddr[t]
		if !ok {
			return
		}
		body := 0
		for k := j; k < len(c.items) && k < j+4; k++ {
			x := c.items[k]
			if x.Opcode == 0x60 {
				if k > j && body > 0 && body <= 3 {
					c.add(it, false, LintInline, "JSR "+c.name(t)+": the routine is "+strconv.Itoa(body)+" bytes; inlining it saves 12 cycles",
						c.name(t), strconv.Itoa(body), "12")
				}
				return
			}
			xo := c.op(x.Opcode)
			if xo.Mode == m6502.Relative || xo.Mnemonic == "JMP" || xo.Mnemonic == "JSR" || xo.Mnemonic == "RTI" || xo.Mnemonic == "BRK" {
				return
			}
			if _, labelled := c.labels[x.Addr]; labelled && k > j {
				return
			}
			body += len(x.Bytes)
		}
	}
}
