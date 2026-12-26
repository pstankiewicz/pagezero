package asmtest

import (
	"context"
	"fmt"
	"strconv"

	"pagezero/internal/m6502"
)

// Program is what the tests run: the assembled bytes and the labels.
type Program struct {
	Load uint16 // address of Data[0]
	Data []byte // at most 65536-Load bytes are used
	// Lookup returns the distinct values of a label (none when it is not in
	// the program, several when it is defined more than once).
	Lookup func(name string) []int64
}

// ROMs are the C64 ROM images of the user's VICE. PageZero never ships
// them; without them a test that runs code in the BASIC or KERNAL area is
// reported as needing them.
type ROMs struct {
	Basic   []byte // 8192 bytes at $A000
	Kernal  []byte // 8192 bytes at $E000
	Chargen []byte // 4096 bytes at $D000 (optional)
}

func (r *ROMs) ok() bool {
	return r != nil && len(r.Basic) == 0x2000 && len(r.Kernal) == 0x2000
}

// Status is the outcome of a test.
type Status uint8

const (
	Pass     Status = iota
	Fail            // ran and returned, but a check failed
	NeedsROM        // ran into the BASIC or KERNAL ROM, which is missing
	Error           // did not return (endless loop, BRK, JAM, empty memory) or could not start
)

// Mismatch is one failed check: what was checked, what the routine left and
// what the test expected, as text ("A", "$31", "$30").
type Mismatch struct {
	What, Got, Want string
	// Hint is set for a mem[...] check that failed at an address under a
	// visible ROM or the I/O area while the RAM underneath held the wanted
	// byte: HintROM or HintIO. Empty otherwise.
	Hint string
}

// The hints of a Mismatch.
const (
	HintROM = "rom" // the address reads BASIC, KERNAL or the character ROM
	HintIO  = "io"  // the address reads the I/O area
)

// The codes of a Result with Status Error or NeedsROM.
const (
	CodeLimit     = "t65_limit"     // Args: limit, PC
	CodeJam       = "t65_jam"       // Args: opcode, PC
	CodeBRK       = "t65_brk"       // Args: PC
	CodeEmpty     = "t65_empty"     // Args: PC
	CodeUnderROM  = "t65_under_rom" // Args: PC, "BASIC", "KERNAL", "CHAR" or "IO"
	CodeROM       = "t65_rom"       // Args: PC, "BASIC" or "KERNAL"
	CodeLabel     = "t65_label"     // Args: label
	CodeAmbiguous = "t65_ambiguous" // Args: label
	CodeRange     = "t65_range"     // Args: value as written, its value
	CodeCanceled  = "t65_canceled"  // no Args
	CodeBudget    = "t65_budget"    // Args: the total budget in cycles
)

// Result is what one test did.
type Result struct {
	Test       *Test
	Status     Status
	Cycles     uint64 // from the first instruction of the routine to its RTS
	Mismatches []Mismatch
	Code       string // set for Error and NeedsROM
	Args       []string
}

// sentinel is the return address the runner pushes before the call: when
// the routine's RTS brings the CPU there with the stack as it was, the
// routine has returned. Nothing is executed at it.
const sentinel = 0xFFFF

// MaxTotalCycles is the budget of one Run: the cycles of all its tests
// together. A test that starts after it is spent is not run and gets
// CodeBudget.
const MaxTotalCycles = 2_000_000_000

// totalBudget is MaxTotalCycles; tests lower it.
var totalBudget uint64 = MaxTotalCycles

// Run runs the tests on the program, each from the same fresh memory. ctx
// stops a long run between and inside tests.
func Run(ctx context.Context, p Program, roms *ROMs, tests []Test) []Result {
	base := newMachine(p, roms)
	out := make([]Result, len(tests))
	m := &machine{}
	var total uint64
	for i := range tests {
		if ctx.Err() != nil {
			out[i] = Result{Test: &tests[i], Status: Error, Code: CodeCanceled}
			continue
		}
		if total >= totalBudget {
			out[i] = Result{Test: &tests[i], Status: Error, Code: CodeBudget, Args: []string{strconv.FormatUint(totalBudget, 10)}}
			continue
		}
		*m = *base
		m.cpu.Bus = m
		out[i] = m.run(ctx, &tests[i], p.Lookup)
		total += out[i].Cycles
	}
	return out
}

// machine is a C64 memory as the CPU sees it: 64 KB of RAM, the ROMs when
// there are any, banked by the processor port at $01, and the I/O area as
// plain memory (no VIC, CIA or SID is emulated; reads give what was
// written). Without ROMs everything is RAM.
type machine struct {
	ram   [0x10000]byte
	io    [0x1000]byte
	known [0x10000 / 8]byte // addresses the program, the test or the CPU wrote
	roms  *ROMs
	cpu   m6502.CPU
}

func (m *machine) mark(a uint16)         { m.known[a>>3] |= 1 << (a & 7) }
func (m *machine) isKnown(a uint16) bool { return m.known[a>>3]&(1<<(a&7)) != 0 }

// romAt reports which ROM the CPU sees at a: "", "BASIC", "KERNAL", "CHAR"
// or "IO".
func (m *machine) romAt(a uint16) string {
	if m.roms == nil {
		return ""
	}
	port := m.ram[1] & 7
	lo, hi, charen := port&1 != 0, port&2 != 0, port&4 != 0
	switch a >> 12 {
	case 0xA, 0xB:
		if lo && hi {
			return "BASIC"
		}
	case 0xD:
		if lo || hi {
			if charen {
				return "IO"
			}
			if len(m.roms.Chargen) == 0x1000 {
				return "CHAR"
			}
			return "IO" // no character ROM: plain memory there too
		}
	case 0xE, 0xF:
		if hi {
			return "KERNAL"
		}
	}
	return ""
}

// Read implements m6502.Bus.
func (m *machine) Read(a uint16) byte {
	if m.roms != nil && a >= 0xA000 {
		switch m.romAt(a) {
		case "BASIC":
			return m.roms.Basic[a-0xA000]
		case "KERNAL":
			return m.roms.Kernal[a-0xE000]
		case "CHAR":
			return m.roms.Chargen[a-0xD000]
		case "IO":
			return m.ioRead(a)
		}
	}
	return m.ram[a]
}

// ioRead reads the I/O area. Only the raster line of the VIC moves (one
// line every 63 cycles, 312 lines), so that code waiting for a line, like
// the KERNAL's screen set-up, goes on.
func (m *machine) ioRead(a uint16) byte {
	line := m.cpu.Cycles / 63 % 312
	switch a {
	case 0xD012:
		return byte(line)
	case 0xD011:
		return m.io[0x11]&0x7F | byte(line>>8)<<7
	}
	return m.io[a-0xD000]
}

// Write implements m6502.Bus. Writes under a ROM go to the RAM below it.
func (m *machine) Write(a uint16, v byte) {
	if m.roms != nil && a>>12 == 0xD && m.romAt(a) == "IO" {
		m.io[a-0xD000] = v
		return
	}
	m.ram[a] = v
	m.mark(a)
}

// newMachine builds the memory every test starts from: with ROMs the KERNAL
// and BASIC are initialised as after a reset (screen, vectors, BASIC
// pointers), then the program is loaded.
func newMachine(p Program, roms *ROMs) *machine {
	m := &machine{}
	m.cpu.Bus = m
	if roms.ok() {
		m.roms = roms
		m.ram[0], m.ram[1] = 0x2F, 0x37
		if !m.boot() {
			// the ROMs do not start like a C64's: run without them
			*m = machine{}
			m.cpu.Bus = m
		}
	}
	end := int(p.Load) + len(p.Data)
	if end > 0x10000 {
		end = 0x10000
	}
	for a := int(p.Load); a < end; a++ {
		m.ram[a] = p.Data[a-int(p.Load)]
		m.mark(uint16(a))
	}
	return m
}

// bootCalls are the KERNAL routines its reset runs (IOINIT, RAMTAS, RESTOR,
// CINT) and the BASIC cold start's own set-up (vectors and RAM), in that
// order; the reset itself would end in BASIC's input loop.
var bootCalls = []uint16{0xFDA3, 0xFD50, 0xFD15, 0xFF5B, 0xE453, 0xE3BF}

func (m *machine) boot() bool {
	for _, a := range bootCalls {
		m.cpu.SP = 0xFF
		m.cpu.P = m6502.FlagI
		r := m.call(context.Background(), a, 5_000_000)
		if r.code != "" {
			return false
		}
	}
	return true
}

// outcome is how a call ended.
type outcome struct {
	code   string
	args   []string
	cycles uint64
}

// call pushes the sentinel and runs the routine at addr until it returns or
// something stops it. Memory and registers are as the caller set them.
func (m *machine) call(ctx context.Context, addr uint16, limit uint64) outcome {
	c := &m.cpu
	ret := uint16(sentinel - 1)
	m.Write(0x0100|uint16(c.SP), byte(ret>>8))
	c.SP--
	m.Write(0x0100|uint16(c.SP), byte(ret))
	c.SP--
	sp := c.SP + 2
	c.PC = addr
	c.IRQ = false
	c.Jammed = false
	start := c.Cycles
	var last byte // opcode of the last instruction
	for n := 0; ; n++ {
		pc := c.PC
		if pc == sentinel && c.SP == sp {
			return outcome{cycles: c.Cycles - start}
		}
		used := c.Cycles - start
		if used >= limit {
			return outcome{code: CodeLimit, args: []string{strconv.FormatUint(limit, 10), hex16(pc)}, cycles: used}
		}
		if n&0x3FF == 0x3FF && ctx.Err() != nil {
			return outcome{code: CodeCanceled, cycles: used}
		}
		if rom := m.romAt(pc); rom == "" || rom == "IO" {
			if !m.isKnown(pc) {
				// a JSR or JMP into the ROM area calls the ROM; anything else
				// that ends there (an RTS with the stack off) is a bug
				jump := last == 0x20 || last == 0x4C || last == 0x6C
				if m.roms == nil && jump && (pc >= 0xA000 && pc < 0xC000 || pc >= 0xE000) {
					name := "KERNAL"
					if pc < 0xC000 {
						name = "BASIC"
					}
					return outcome{code: CodeROM, args: []string{hex16(pc), name}, cycles: used}
				}
				return outcome{code: CodeEmpty, args: []string{hex16(pc)}, cycles: used}
			}
		}
		if last = m.Read(pc); last == 0x00 {
			return outcome{code: CodeBRK, args: []string{hex16(pc)}, cycles: used}
		}
		c.Step()
		if c.Jammed {
			return outcome{code: CodeJam, args: []string{hex8(m.Read(c.JamPC)), hex16(c.JamPC)}, cycles: c.Cycles - start}
		}
	}
}

// run runs one test on a copy of the base machine.
func (m *machine) run(ctx context.Context, t *Test, lookup func(string) []int64) Result {
	res := Result{Test: t}
	fail := func(code string, args ...string) Result {
		res.Status, res.Code, res.Args = Error, code, args
		return res
	}
	r := resolver{lookup: lookup}
	call := r.addr(t.Call)
	if r.code != "" {
		return fail(r.code, r.args...)
	}
	c := &m.cpu
	c.A, c.X, c.Y, c.SP = 0, 0, 0, 0xFF
	c.P = m6502.FlagI
	for _, it := range t.Setup {
		switch it.Kind {
		case KindReg:
			v := r.byte(it.Values[0])
			switch it.Name {
			case "a":
				c.A = v
			case "x":
				c.X = v
			case "y":
				c.Y = v
			case "sp":
				c.SP = v
			case "p":
				c.P = m6502.Flags(v) &^ m6502.FlagB
			}
		case KindFlag:
			c.P = setFlag(c.P, flagBit(it.Name), it.Values[0].Num == 1)
		case KindMem:
			a := r.addr(it.Addr)
			for i, v := range it.Values {
				if it.RAM {
					m.ram[a+uint16(i)] = r.byte(v)
					m.mark(a + uint16(i))
				} else {
					m.Write(a+uint16(i), r.byte(v))
				}
			}
		}
		if r.code != "" {
			return fail(r.code, r.args...)
		}
	}
	if rom := m.romAt(call); rom != "" && m.isKnown(call) {
		// the code is in RAM below a ROM that is switched on: the CPU would
		// run the ROM instead
		return fail(CodeUnderROM, hex16(call), rom)
	}
	o := m.call(ctx, call, t.Limit)
	res.Cycles = o.cycles
	if o.code == CodeLimit && m.romAt(c.PC) != "" {
		// stopped inside a ROM while the routine sits below one: it was
		// switched on while the test ran
		if rom := m.romAt(call); rom != "" && m.isKnown(call) {
			return fail(CodeUnderROM, hex16(call), rom)
		}
	}
	switch {
	case o.code == CodeROM:
		res.Status, res.Code, res.Args = NeedsROM, o.code, o.args
		return res
	case o.code != "":
		return fail(o.code, o.args...)
	}
	for _, it := range t.Expect {
		switch it.Kind {
		case KindReg:
			want := r.byte(it.Values[0])
			var got byte
			switch it.Name {
			case "a":
				got = c.A
			case "x":
				got = c.X
			case "y":
				got = c.Y
			case "sp":
				got = c.SP
			case "p":
				// B is not a flag of the register; bit 5 always reads as set
				got = byte(c.P) | 0x20
				want |= 0x20
				want &^= 0x10
				got &^= 0x10
			}
			if got != want && r.code == "" {
				res.Mismatches = append(res.Mismatches, Mismatch{What: regName(it.Name), Got: hex8(got), Want: hex8(want)})
			}
		case KindFlag:
			got := c.P&flagBit(it.Name) != 0
			if want := it.Values[0].Num == 1; got != want {
				res.Mismatches = append(res.Mismatches, Mismatch{What: regName(it.Name), Got: bit(got), Want: bit(want)})
			}
		case KindMem:
			a := r.addr(it.Addr)
			for i, v := range it.Values {
				want := r.byte(v)
				if r.code != "" {
					break
				}
				at := a + uint16(i)
				if it.RAM {
					if got := m.ram[at]; got != want {
						res.Mismatches = append(res.Mismatches, Mismatch{What: "ram[" + hex16(at) + "]", Got: hex8(got), Want: hex8(want)})
					}
				} else if got := m.Read(at); got != want {
					mm := Mismatch{What: "mem[" + hex16(at) + "]", Got: hex8(got), Want: hex8(want)}
					if m.ram[at] == want {
						switch m.romAt(at) {
						case "BASIC", "KERNAL", "CHAR":
							mm.Hint = HintROM
						case "IO":
							mm.Hint = HintIO
						}
					}
					res.Mismatches = append(res.Mismatches, mm)
				}
			}
		case KindCycles:
			if !cmpOK(o.cycles, it.Cmp, it.Cycles) {
				res.Mismatches = append(res.Mismatches, Mismatch{What: "cycles", Got: strconv.FormatUint(o.cycles, 10),
					Want: it.Cmp.String() + " " + strconv.FormatUint(it.Cycles, 10)})
			}
		}
		if r.code != "" {
			return fail(r.code, r.args...)
		}
	}
	if len(res.Mismatches) > 0 {
		res.Status = Fail
	}
	return res
}

// resolver turns values into numbers; the first problem is kept in code.
type resolver struct {
	lookup func(string) []int64
	code   string
	args   []string
}

func (r *resolver) value(v Value) int64 {
	if r.code != "" {
		return 0
	}
	n := v.Num
	if v.Label != "" {
		var vals []int64
		if r.lookup != nil {
			vals = r.lookup(v.Label)
		}
		switch {
		case len(vals) == 0:
			r.code, r.args = CodeLabel, []string{v.Label}
			return 0
		case len(vals) > 1:
			r.code, r.args = CodeAmbiguous, []string{v.Label}
			return 0
		}
		n += vals[0]
	}
	switch v.Part {
	case Low:
		n &= 0xFF
	case High:
		n = n >> 8 & 0xFF
	}
	return n
}

func (r *resolver) addr(v Value) uint16 {
	n := r.value(v)
	if r.code == "" && (n < 0 || n > 0xFFFF) {
		r.code, r.args = CodeRange, []string{v.Text, strconv.FormatInt(n, 10)}
	}
	return uint16(n)
}

func (r *resolver) byte(v Value) byte {
	n := r.value(v)
	if r.code == "" && (n < -128 || n > 0xFF) {
		r.code, r.args = CodeRange, []string{v.Text, strconv.FormatInt(n, 10)}
	}
	return byte(n)
}

func flagBit(name string) m6502.Flags {
	switch name {
	case "c":
		return m6502.FlagC
	case "z":
		return m6502.FlagZ
	case "i":
		return m6502.FlagI
	case "d":
		return m6502.FlagD
	case "v":
		return m6502.FlagV
	}
	return m6502.FlagN
}

func setFlag(p, f m6502.Flags, on bool) m6502.Flags {
	if on {
		return p | f
	}
	return p &^ f
}

func cmpOK(got uint64, c Cmp, want uint64) bool {
	switch c {
	case CmpLe:
		return got <= want
	case CmpGe:
		return got >= want
	case CmpLt:
		return got < want
	case CmpGt:
		return got > want
	}
	return got == want
}

func regName(n string) string {
	switch n {
	case "sp":
		return "SP"
	case "a", "x", "y", "p", "c", "z", "i", "d", "v", "n":
		return string(n[0] - 'a' + 'A')
	}
	return n
}

func bit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func hex8(v byte) string    { return fmt.Sprintf("$%02X", v) }
func hex16(v uint16) string { return fmt.Sprintf("$%04X", v) }
