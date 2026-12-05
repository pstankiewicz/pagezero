package memdoc

// The ROM routines of the BASIC and KERNAL layers are described in our own
// words, written from a disassembly of the ROM images of the user's VICE
// installation, which are never part of the repository (see docs/memdoc.md).
// The tests here check the structure of that data against the images, when
// they are found, and its text without them:
//
//   - every routine that a JSR, a vector or a dispatch table reaches has an
//     entry of its own, and every code entry starts where the ROM runs an
//     instruction;
//   - every entry of the two ROM layers has a functional text in both
//     languages: what the routine is for, not a list of what it touches.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"pagezero/internal/m6502"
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

// scan follows the code of the ROM from the named entries and the vectors.
type scan struct {
	mem    []byte
	insn   map[int]bool  // addresses where an instruction the flow reaches starts
	jsr    map[int][]int // JSR target -> sources
	jmp    map[int][]int // JMP target -> sources
	tables map[int]bool  // targets named by dispatch tables and vectors
	branch map[int]bool  // targets of branches
}

func newScan(s *Set, mem []byte) *scan {
	sc := &scan{mem: mem, insn: map[int]bool{}, jsr: map[int][]int{}, jmp: map[int][]int{}, tables: map[int]bool{}, branch: map[int]bool{}}
	var work []int
	push := func(a int) {
		if inROM(a) && !sc.insn[a] {
			sc.insn[a] = true
			work = append(work, a)
		}
	}
	for _, l := range []Layer{LayerBASIC, LayerKERNAL} {
		for _, e := range s.layers[l] {
			if e.Kind == "code" && e.Name != "" {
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
	for a := 0xA00C; a < 0xA052; a += 2 { // the statement table: address minus one
		tab(word(a) + 1)
	}
	for a := 0xA052; a < 0xA080; a += 2 { // the function table: the addresses
		tab(word(a))
	}
	for a := 0xA081; a < 0xA09E; a += 3 { // the operator table: priority, address minus one
		tab(word(a) + 1)
	}
	for _, v := range []int{0xFFFA, 0xFFFC, 0xFFFE, 0xA000, 0xA002} {
		tab(word(v))
	}
	for _, a := range extraStarts {
		tab(a)
	}
	for a := 0xFF81; a < 0xFFF6; a += 3 { // the KERNAL jump table: JMP to the routine or through a vector
		if mem[a] == 0x4C {
			tab(word(a + 1))
		}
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
				pc = -1
			case "RTS", "RTI", "BRK":
				pc = -1
			}
			if pc < 0 {
				break
			}
			if op.Mode == m6502.Relative {
				t := pc + 2 + int(int8(mem[pc+1]))
				sc.branch[t] = true
				push(t)
			}
			pc += size
			if sc.insn[pc] {
				break
			}
		}
	}
	return sc
}

// routineStarts lists the addresses that must be entries: targets of a JSR,
// of a vector or dispatch table, and of a jump from another routine.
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
		if inROM(t) && sc.insn[t] {
			out = append(out, t)
		}
	}
	sort.Ints(out)
	return out
}

// extraStarts are routines no JSR names: a part of the RS-232 transmitter
// that follows the data bits, the byte store of the receiver, and the
// character put of the RS-232 output, the common start of the tape read and
// write, and the default of the keyboard decode vector KEYLOG.
var extraStarts = []int{0xEED7, 0xEF97, 0xF014, 0xF875, 0xEB48}

func parentOf(s *Set, a int) *Entry {
	l := LayerBASIC
	if a >= 0xE000 {
		l = LayerKERNAL
	}
	return s.find(l, uint16(a))
}

func romSet(t *testing.T) (*Set, *scan) {
	t.Helper()
	mem, ok := romMem()
	if !ok {
		t.Skip("the VICE ROM images are not found (set PAGEZERO_ROM_DIR)")
	}
	s := c64(t)
	return s, newScan(s, mem)
}

// TestRoutinesAreFoundInTheROM: with the ROM images at hand, every code
// entry starts at an instruction that the flow of the ROM reaches from the
// named entries and the vectors (an entry cut in the middle of an
// instruction does not), and every routine the flow names has an entry.
func TestRoutinesAreFoundInTheROM(t *testing.T) {
	s, sc := romSet(t)
	for _, l := range []Layer{LayerBASIC, LayerKERNAL} {
		for _, e := range s.layers[l] {
			if e.Kind == "code" && !sc.insn[int(e.Lo)] {
				t.Errorf("%s %s: no instruction the ROM runs starts there", l, describe(e))
			}
		}
	}
	var missing []string
	for _, a := range sc.routineStarts(s) {
		if e := parentOf(s, a); e == nil || e.Kind != "code" || int(e.Lo) != a {
			missing = append(missing, hex4(uint16(a)))
		}
	}
	if len(missing) > 0 {
		t.Errorf("routines without an entry: %v", missing)
	}
}

// TestEntriesEndOnInstructions: a code entry ends where an instruction ends,
// unless the next entry is a place some other code jumps or branches to (the
// way a BIT opcode hides a second entry point).
func TestEntriesEndOnInstructions(t *testing.T) {
	s, sc := romSet(t)
	for _, l := range []Layer{LayerBASIC, LayerKERNAL} {
		es := s.layers[l]
		for i, e := range es {
			if e.Kind != "code" || i+1 == len(es) || int(e.Hi)+1 != int(es[i+1].Lo) {
				continue
			}
			pc := int(e.Lo)
			for pc <= int(e.Hi) {
				pc += int(m6502.Opcodes[sc.mem[pc]].Size)
			}
			if pc == int(e.Hi)+1 {
				continue
			}
			n := int(es[i+1].Lo)
			if len(sc.jsr[n]) == 0 && len(sc.jmp[n]) == 0 && !sc.tables[n] && !sc.branch[n] {
				t.Errorf("%s: the instruction at its end runs into %s", describe(e), describe(es[i+1]))
			}
		}
	}
}

// pendingText lists the address ranges of the ROM layers whose descriptions
// are not yet written as functional prose. It is empty when the work is done.
var pendingText = [][2]int{{0xA000, 0xB848}, {0xE0F9, 0xE263}, {0xE37B, 0xFFFF}}

func pending(e *Entry) bool {
	for _, r := range pendingText {
		if int(e.Lo) >= r[0] && int(e.Lo) <= r[1] {
			return true
		}
	}
	return false
}

// TestROMEntriesHaveFunctionalText: every entry of the BASIC and KERNAL ROM
// layers has a text, in each language, of a few sentences. A bare name, a
// list of the cells a routine touches and the text of the first generator
// are not enough. No ROM images are needed.
func TestROMEntriesHaveFunctionalText(t *testing.T) {
	s := c64(t)
	for _, l := range []Layer{LayerBASIC, LayerKERNAL} {
		for _, e := range s.layers[l] {
			if pending(e) {
				continue
			}
			for i, lang := range Languages {
				txt := e.text[i]
				if strings.HasPrefix(txt, "Internal routine of the ") || strings.HasPrefix(txt, "Procedura wewnętrzna ROM-u") {
					t.Errorf("%s: the %s text is the old list of touched cells", describe(e), lang)
				}
				if n := len(strings.Fields(txt)); n < 9 {
					t.Errorf("%s: the %s text has %d words, a functional text needs at least 9", describe(e), lang, n)
				}
			}
			if e.text[0] == e.text[1] {
				t.Errorf("%s: the Polish text is a copy of the English one", describe(e))
			}
		}
	}
}
