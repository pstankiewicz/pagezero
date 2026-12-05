package memdoc

// The ROM routines between the well-known entry points are found and
// described by reading the ROM images of the user's VICE installation, which
// are never part of the repository:
//
//	PAGEZERO_ROM_GEN=1 go test ./internal/memdoc -run TestGenerateRoutines
//
// writes the data files of the BASIC and KERNAL layers again, with every
// routine that a JSR (or a jump from another routine, or a dispatch table)
// reaches as an entry of its own. The description of such a routine is made
// from what the code does: which cells it reads and writes, what it calls and
// how it ends, with the names of the cells and routines of this data. The
// tests below check, without the ROMs when they are not found, that the data
// is as the generator leaves it, and, with them, that every routine entry
// starts at an instruction the ROM reaches.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"pagezero/internal/m6502"
	"pagezero/internal/machine"
)

// romMem loads the BASIC and KERNAL ROM images into a 64 KB array. ok is
// false when they are not found.
func romMem() (mem []byte, ok bool) {
	dirs := []string{os.Getenv("PAGEZERO_ROM_DIR"), "/opt/homebrew/share/vice/C64", "/usr/local/share/vice/C64",
		"/usr/share/vice/C64", "/usr/lib/vice/C64", "/Applications/VICE.app/Contents/Resources/share/vice/C64"}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		k, err1 := os.ReadFile(filepath.Join(d, "kernal-901227-03.bin"))
		b, err2 := os.ReadFile(filepath.Join(d, "basic-901226-01.bin"))
		if err1 != nil || err2 != nil || len(k) != 8192 || len(b) != 8192 {
			continue
		}
		mem = make([]byte, 0x10000)
		copy(mem[0xE000:], k)
		copy(mem[0xA000:], b)
		return mem, true
	}
	return nil, false
}

func inROM(a int) bool { return a >= 0xA000 && a < 0xC000 || a >= 0xE000 && a < 0xFF81 }

// scan follows the code of the ROM from the entries and the vectors.
type scan struct {
	mem     []byte
	insn    map[int]bool   // addresses where an instruction the flow reaches starts
	jsr     map[int][]int  // JSR target -> sources
	jmp     map[int][]int  // JMP target -> sources
	tables  map[int]bool   // targets named by dispatch tables and vectors
	flowing map[int]string // instruction -> kind of end ("rts", "jmp", "rti"), for terminators
}

func newScan(s *Set, mem []byte) *scan {
	sc := &scan{mem: mem, insn: map[int]bool{}, jsr: map[int][]int{}, jmp: map[int][]int{}, tables: map[int]bool{}, flowing: map[int]string{}}
	var work []int
	push := func(a int) {
		if inROM(a) && !sc.insn[a] {
			sc.insn[a] = true
			work = append(work, a)
		}
	}
	for _, l := range []Layer{LayerBASIC, LayerKERNAL} {
		for _, e := range s.layers[l] {
			if e.Kind == "code" {
				push(int(e.Lo))
			}
		}
	}
	word := func(a int) int { return int(mem[a]) | int(mem[a+1])<<8 }
	tab := func(a int) { sc.tables[a] = true; push(a) }
	for a := 0xFD30; a < 0xFD50; a += 2 { // the default I/O vectors
		tab(word(a))
	}
	for a := 0xE447; a < 0xE453; a += 2 { // the default BASIC vectors
		tab(word(a))
	}
	for a := 0xFD9B; a < 0xFDA3; a += 2 { // the IRQ vectors of the tape, copied to CINV by $FCBD
		tab(word(a))
	}
	for a := 0xA00C; a < 0xA080; a += 2 { // the statement and function tables: address minus one
		tab(word(a) + 1)
	}
	for _, v := range []int{0xFFFA, 0xFFFC, 0xFFFE, 0xA000, 0xA002} {
		tab(word(v))
	}
	for len(work) > 0 {
		pc := work[len(work)-1]
		work = work[:len(work)-1]
		sc.insn[pc] = true
		for inROM(pc) {
			op := m6502.Opcodes[mem[pc]]
			size := int(op.Size)
			if pc+size > 0x10000 {
				break
			}
			sc.insn[pc] = true
			switch op.Mnemonic {
			case "JSR":
				t := word(pc + 1)
				sc.jsr[t] = append(sc.jsr[t], pc)
				push(t)
			case "JMP":
				if op.Mode == m6502.Absolute {
					t := word(pc + 1)
					sc.jmp[t] = append(sc.jmp[t], pc)
					push(t)
				}
				sc.flowing[pc] = "jmp"
				pc = -1
			case "RTS":
				sc.flowing[pc] = "rts"
				pc = -1
			case "RTI":
				sc.flowing[pc] = "rti"
				pc = -1
			case "BRK":
				pc = -1
			}
			if pc < 0 {
				break
			}
			if op.Mode == m6502.Relative {
				push(pc + 2 + int(int8(mem[pc+1])))
			}
			pc += size
			if sc.insn[pc] {
				break
			}
		}
	}
	return sc
}

// routineStarts lists the addresses that are new entries: targets of a JSR,
// of a vector or dispatch table, and of a jump from another part of the ROM,
// that are not entries yet and not inside a table or text.
func (sc *scan) routineStarts(s *Set) []int {
	cand := map[int]bool{}
	for t := range sc.jsr {
		cand[t] = true
	}
	for t := range sc.tables {
		cand[t] = true
	}
	for t, srcs := range sc.jmp {
		for _, src := range srcs {
			pa, pb := parentOf(s, src), parentOf(s, t)
			if pa == nil || pb == nil || pa != pb {
				cand[t] = true
			}
		}
	}
	// Places that only a branch of the same routine or a computed jump reaches,
	// and that are routines of their own all the same.
	for _, t := range extraStarts {
		cand[t] = true
	}
	var out []int
	for t := range cand {
		if !inROM(t) || !sc.insn[t] {
			continue
		}
		l := LayerBASIC
		if t >= 0xE000 {
			l = LayerKERNAL
		}
		e := s.find(l, uint16(t))
		if e == nil || e.Kind != "code" || int(e.Lo) == t && !isGenerated(e) {
			continue
		}
		out = append(out, t)
	}
	sort.Ints(out)
	return out
}

// extraStarts are routines no JSR names: a part of the RS-232 transmitter
// that follows the data bits, the byte store of the receiver, and the
// character put of the RS-232 output, and the common start of the tape
// read and write.
var extraStarts = []int{0xEED7, 0xEF97, 0xF014, 0xF875}

// isGenerated says whether an entry is a routine this generator described.
func isGenerated(e *Entry) bool {
	return e.Kind == "code" && e.Name == "" && strings.HasPrefix(e.text[0], "Internal routine of the ")
}

func parentOf(s *Set, a int) *Entry {
	l := LayerBASIC
	if a >= 0xE000 {
		l = LayerKERNAL
	}
	return s.find(l, uint16(a))
}

// ---- describing ----

type facts struct {
	calls, jumps, reads, writes, pointers []string
	rts, rti                              bool
	falls                                 bool
	bytes                                 int
}

// cellName names the cell an address belongs to: the name of its entry, and
// for a register or a cell of the low pages the address of the entry.
func (g *gen) cellName(a int) string {
	c := g.s.Cell(uint16(a))
	for _, r := range c.Roles {
		if r.Port == c.DefaultPort && r.Doc.Entry != nil {
			e := r.Doc.Entry
			if e.Name == "" {
				break
			}
			if e.Lo < 0x100 || e.Lo >= 0xD000 && e.Lo < 0xE000 {
				return e.Name + " (" + hex4(e.Lo) + ")"
			}
			return e.Name
		}
	}
	return hex4(uint16(a))
}

func (g *gen) routineName(a int) string {
	if inROM(a) {
		if e := parentOf(g.s, a); e != nil && int(e.Lo) == a && e.Name != "" {
			return e.Name
		}
		return hex4(uint16(a))
	}
	return g.cellName(a)
}

type gen struct {
	s   *Set
	sc  *scan
	mem []byte
}

var readOps = map[string]bool{"LDA": true, "LDX": true, "LDY": true, "ADC": true, "SBC": true, "AND": true, "ORA": true,
	"EOR": true, "CMP": true, "CPX": true, "CPY": true, "BIT": true}
var writeOps = map[string]bool{"STA": true, "STX": true, "STY": true}
var rmwOps = map[string]bool{"INC": true, "DEC": true, "ASL": true, "LSR": true, "ROL": true, "ROR": true}

// describe collects the facts of the reachable instructions of [lo, hi].
func (g *gen) describe(lo, hi int) facts {
	var f facts
	seen := map[string]map[string]bool{}
	add := func(list *[]string, kind, name string) {
		if seen[kind] == nil {
			seen[kind] = map[string]bool{}
		}
		if !seen[kind][name] {
			seen[kind][name] = true
			*list = append(*list, name)
		}
	}
	last := -1
	for pc := lo; pc <= hi; pc++ {
		if !g.sc.insn[pc] {
			continue
		}
		op := m6502.Opcodes[g.mem[pc]]
		last = pc
		f.bytes += int(op.Size)
		operand := int(g.mem[pc+1])
		if op.Size == 3 {
			operand |= int(g.mem[pc+2]) << 8
		}
		switch op.Mnemonic {
		case "JSR":
			if operand < lo || operand > hi {
				add(&f.calls, "c", g.routineName(operand))
			}
			continue
		case "JMP":
			if op.Mode == m6502.Indirect {
				add(&f.jumps, "j", "("+g.cellName(operand)+")")
			} else if operand < lo || operand > hi {
				add(&f.jumps, "j", g.routineName(operand))
			}
			continue
		case "RTS":
			f.rts = true
		case "RTI":
			f.rti = true
		}
		mode := op.Mode
		switch {
		case mode == m6502.IndirectY || mode == m6502.IndirectX:
			add(&f.pointers, "p", g.cellName(operand))
		case mode == m6502.ZeroPage || mode == m6502.ZeroPageX || mode == m6502.ZeroPageY || mode == m6502.Absolute || mode == m6502.AbsoluteX || mode == m6502.AbsoluteY:
			if op.Mnemonic == "JSR" {
				break
			}
			name := g.cellName(operand)
			switch {
			case readOps[op.Mnemonic]:
				add(&f.reads, "r", name)
			case writeOps[op.Mnemonic]:
				add(&f.writes, "w", name)
			case rmwOps[op.Mnemonic]:
				add(&f.reads, "r", name)
				add(&f.writes, "w", name)
			}
		}
	}
	if last >= 0 {
		op := m6502.Opcodes[g.mem[last]]
		f.falls = op.Mnemonic != "RTS" && op.Mnemonic != "RTI" && op.Mnemonic != "JMP" && op.Mnemonic != "BRK"
	}
	return f
}

func list(items []string, max int) string {
	if len(items) <= max {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:max], ", ") + fmt.Sprintf(" (+%d)", len(items)-max)
}

// text makes the English and Polish description of a routine.
func (g *gen) text(lo, hi int, prev string) (en, pl string) {
	f := g.describe(lo, hi)
	rom, romPL := "BASIC ROM", "ROM-u BASIC-a"
	if lo >= 0xE000 {
		rom, romPL = "KERNAL ROM chip", "układu ROM KERNAL-a"
	}
	size := hi - lo + 1
	en = fmt.Sprintf("Internal routine of the %s, %d bytes, after %s.", rom, size, prev)
	pl = fmt.Sprintf("Procedura wewnętrzna %s, %d bajtów, za %s.", romPL, size, prev)
	if len(f.calls) > 0 {
		en += " Calls " + list(f.calls, 8) + "."
		pl += " Wywołuje " + list(f.calls, 8) + "."
	}
	if len(f.reads) > 0 {
		en += " Reads " + list(f.reads, 8) + "."
		pl += " Czyta " + list(f.reads, 8) + "."
	}
	if len(f.writes) > 0 {
		en += " Writes " + list(f.writes, 8) + "."
		pl += " Zapisuje " + list(f.writes, 8) + "."
	}
	if len(f.pointers) > 0 {
		en += " Works through the pointers " + list(f.pointers, 6) + "."
		pl += " Pracuje przez wskaźniki " + list(f.pointers, 6) + "."
	}
	switch {
	case f.rts:
		en += " Returns with RTS."
		pl += " Wraca przez RTS."
	case f.rti:
		en += " Returns from the interrupt (RTI)."
		pl += " Wraca z przerwania (RTI)."
	}
	if len(f.jumps) > 0 {
		en += " Jumps to " + list(f.jumps, 4) + "."
		pl += " Skacze do " + list(f.jumps, 4) + "."
	}
	if f.falls && !f.rts && len(f.jumps) == 0 {
		en += " Runs on into the next routine."
		pl += " Przechodzi dalej do następnej procedury."
	}
	return en, pl
}

// ---- writing the data files ----

func writeEntries(es []*Entry, header string) string {
	var b strings.Builder
	b.WriteString(header)
	for _, e := range es {
		name := e.Name
		if name == "" {
			name = "-"
		}
		rng := hex4(e.Lo)[1:]
		if e.Hi != e.Lo {
			rng += "-" + hex4(e.Hi)[1:]
		}
		kind := e.Kind
		if e.Access != AccessNone {
			kind += ":" + e.Access.String()
		}
		b.WriteString("\n@ " + string(e.Layer) + " " + rng + " " + name + " " + kind)
		for _, a := range e.Aliases {
			b.WriteString(" " + a)
		}
		b.WriteString("\n")
		for i, l := range Languages {
			b.WriteString(l + " " + e.text[i] + "\n")
		}
		for _, f := range e.Fields {
			fn := f.Name
			if fn == "" {
				fn = "-"
			}
			b.WriteString("b " + f.Bits() + " " + fn + "\n")
			for i, l := range Languages {
				b.WriteString(l + " " + f.text[i] + "\n")
			}
		}
	}
	return b.String()
}

// generated builds the entries of one layer with the routines added.
func (g *gen) generated(l Layer) []*Entry {
	starts := g.sc.routineStarts(g.s)
	// Start from the entries without the routines found earlier: they join the
	// entry before them again.
	var base []*Entry
	for _, e := range g.s.layers[l] {
		if n := len(base); n > 0 && isGenerated(e) {
			joined := *base[n-1]
			joined.Hi = e.Hi
			base[n-1] = &joined
			continue
		}
		base = append(base, e)
	}
	var out []*Entry
	for _, e := range base {
		var cut []int
		for _, st := range starts {
			if st > int(e.Lo) && st <= int(e.Hi) {
				cut = append(cut, st)
			}
		}
		if len(cut) == 0 || e.Kind != "code" {
			out = append(out, e)
			continue
		}
		first := *e
		first.Hi = uint16(cut[0] - 1)
		out = append(out, &first)
		prev := hex4(e.Lo)
		if e.Name != "" {
			prev = e.Name + " (" + hex4(e.Lo) + ")"
		}
		for i, st := range cut {
			hi := int(e.Hi)
			if i+1 < len(cut) {
				hi = cut[i+1] - 1
			}
			en, pl := g.text(st, hi, prev)
			out = append(out, &Entry{Layer: l, Lo: uint16(st), Hi: uint16(hi), Kind: "code", text: []string{en, pl}})
		}
	}
	return out
}

func newGen(t *testing.T) *gen {
	t.Helper()
	mem, ok := romMem()
	if !ok {
		t.Skip("the VICE ROM images are not found (set PAGEZERO_ROM_DIR)")
	}
	s := c64(t)
	return &gen{s: s, sc: newScan(s, mem), mem: mem}
}

const basicHeader = "# Commodore 64: the BASIC ROM, $A000-$BFFF (layer basic).\n# The routines between the well-known entry points were found and described by reading the ROM\n# (internal/memdoc/romscan_test.go); see docs/memdoc.md. The texts are our own.\n"
const kernalHeader = "# Commodore 64: the KERNAL ROM chip, $E000-$FFFF (layer kernal). It holds the second half of BASIC\n# ($E000-$E4AB), the KERNAL proper, the jump table and the hardware vectors.\n# The routines between the well-known entry points were found and described by reading the ROM\n# (internal/memdoc/romscan_test.go); see docs/memdoc.md. The texts are our own.\n"

func TestGenerateRoutines(t *testing.T) {
	if os.Getenv("PAGEZERO_ROM_GEN") == "" {
		t.Skip("set PAGEZERO_ROM_GEN=1 to write the data files")
	}
	g := newGen(t)
	for _, f := range []struct {
		layer  Layer
		file   string
		header string
	}{{LayerBASIC, "data/c64/basicrom.txt", basicHeader}, {LayerKERNAL, "data/c64/kernal.txt", kernalHeader}} {
		es := g.generated(f.layer)
		if err := os.WriteFile(f.file, []byte(writeEntries(es, f.header)), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d entries", f.file, len(es))
	}
}

// TestRoutinesAreFoundInTheROM: with the ROM images at hand, every entry of
// the code kind starts at an instruction the flow of the ROM reaches, and
// the generator would add no routine that the data lacks.
func TestRoutinesAreFoundInTheROM(t *testing.T) {
	g := newGen(t)
	for _, l := range []Layer{LayerBASIC, LayerKERNAL} {
		for _, e := range g.s.layers[l] {
			if e.Kind == "code" && !g.sc.insn[int(e.Lo)] {
				t.Errorf("%s %s: no instruction the ROM runs starts there", l, describe(e))
			}
		}
		var missing []string
		for _, a := range g.sc.routineStarts(g.s) {
			if e := parentOf(g.s, a); e == nil || int(e.Lo) != a {
				missing = append(missing, hex4(uint16(a)))
			}
		}
		if len(missing) > 0 {
			t.Errorf("routines without an entry: %v", missing)
			break
		}
	}
}

// TestGeneratedTextsAreCurrent: the described routines have the text the
// generator makes from the ROM (an edit of the data or of the ROM image
// shows here).
func TestGeneratedTextsAreCurrent(t *testing.T) {
	g := newGen(t)
	for _, l := range []Layer{LayerBASIC, LayerKERNAL} {
		es := g.s.layers[l]
		for i, e := range es {
			if !isGenerated(e) {
				continue
			}
			prev := hex4(es[i-1].Lo)
			if es[i-1].Name != "" {
				prev = es[i-1].Name + " (" + hex4(es[i-1].Lo) + ")"
			}
			// The text names the entry the routine was cut from.
			j := i - 1
			for j > 0 && strings.HasPrefix(es[j].text[0], "Internal routine of the ") {
				j--
			}
			prev = hex4(es[j].Lo)
			if es[j].Name != "" {
				prev = es[j].Name + " (" + hex4(es[j].Lo) + ")"
			}
			en, pl := g.text(int(e.Lo), int(e.Hi), prev)
			if en != e.text[0] || pl != e.text[1] {
				t.Errorf("%s: the text is not what the ROM gives:\n have %s\n want %s", describe(e), e.text[0], en)
			}
		}
	}
}

var _ = machine.C64
