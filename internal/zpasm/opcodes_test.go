package zpasm

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/m6502"
)

// sampleOperand returns the source text of an operand for a mode and the
// bytes it encodes to (after the opcode) at address pc.
func sampleOperand(m m6502.Mode, pc int) (text string, enc []byte) {
	switch m {
	case m6502.Implied, m6502.Accumulator:
		return "", nil
	case m6502.Immediate:
		return "#$12", []byte{0x12}
	case m6502.ZeroPage:
		return "$12", []byte{0x12}
	case m6502.ZeroPageX:
		return "$12,x", []byte{0x12}
	case m6502.ZeroPageY:
		return "$12,y", []byte{0x12}
	case m6502.Absolute:
		return "$1234", []byte{0x34, 0x12}
	case m6502.AbsoluteX:
		return "$1234,x", []byte{0x34, 0x12}
	case m6502.AbsoluteY:
		return "$1234,y", []byte{0x34, 0x12}
	case m6502.Indirect:
		return "($1234)", []byte{0x34, 0x12}
	case m6502.IndirectX:
		return "($12,x)", []byte{0x12}
	case m6502.IndirectY:
		return "($12),y", []byte{0x12}
	case m6502.Relative:
		return "*+7", []byte{5}
	}
	panic("mode")
}

func opcodeNames() []string {
	var names []string
	for n := range mnTable {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// TestEveryOpcodeEveryMode checks, table driven against m6502, that every
// mnemonic name zpasm knows assembles in every addressing mode it has to
// the opcode the table says, and that all 256 opcodes can be produced.
func TestEveryOpcodeEveryMode(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64} {
		d := d
		t.Run(d.String(), func(t *testing.T) {
			seen := map[byte]bool{}
			for _, name := range opcodeNames() {
				mn := mnTable[name]
				for mode := m6502.Mode(0); mode <= m6502.Relative; mode++ {
					code := mn.modes[mode]
					if code < 0 {
						continue
					}
					op := m6502.Opcodes[code]
					if op.Mode != mode {
						t.Fatalf("%s mode %d: table says opcode $%02x has mode %d", name, mode, code, op.Mode)
					}
					text, enc := sampleOperand(mode, 0x1000)
					src := fmt.Sprintf("* = $1000\n %s %s\n", name, text)
					if d == Tass64 {
						src = "* = $1000\n " + name + " " + text + "\n"
					}
					res := Assemble(Options{Dialect: d, Entry: "t.asm", Files: MapSource{"t.asm": src}})
					if !res.OK() {
						t.Fatalf("%s %s: %s", name, text, diagText(res))
					}
					want := append([]byte{byte(code)}, enc...)
					if got := res.Image(); !bytes.Equal(got, want) {
						t.Fatalf("%s %s: got % x, want % x", name, text, got, want)
					}
					if len(res.Items) != 1 {
						t.Fatalf("%s %s: %d items", name, text, len(res.Items))
					}
					it := res.Items[0]
					if it.Cycles != int(op.Cycles) || it.Extra != op.Extra || it.Opcode != byte(code) {
						t.Fatalf("%s %s: cycles %d/%v opcode %02x, want %d/%v", name, text, it.Cycles, it.Extra, it.Opcode, op.Cycles, op.Extra)
					}
					seen[byte(code)] = true
				}
			}
			// every opcode of the matrix must be reachable by some name
			var missing []string
			for code := 0; code < 256; code++ {
				if !seen[byte(code)] {
					o := m6502.Opcodes[code]
					missing = append(missing, fmt.Sprintf("$%02x %s", code, o.Mnemonic))
				}
			}
			// duplicates (the same mnemonic and mode more than once) are
			// reached through the first one only
			for _, m := range missing {
				code, _ := strconv.ParseUint(m[1:3], 16, 8)
				o := m6502.Opcodes[code]
				first := mnTable[strings.ToLower(o.Mnemonic)].modes[o.Mode]
				if first < 0 || m6502.Opcodes[first].Mode != o.Mode || m6502.Opcodes[first].Mnemonic != o.Mnemonic && m6502.Opcodes[first].Alias == "" {
					t.Errorf("opcode %s cannot be assembled", m)
				}
			}
		})
	}
}

// opcodeSource builds a source with a line for every mnemonic name and mode.
func opcodeSource(d Dialect, skip map[int]bool) (string, []string) {
	var sb strings.Builder
	var lines []string
	if d == ACME {
		sb.WriteString("* = $1000\n")
	} else {
		sb.WriteString(".cpu \"6502i\"\n* = $1000\n")
	}
	lines = append(lines, "", "")
	n := 2
	for _, name := range opcodeNames() {
		mn := mnTable[name]
		for mode := m6502.Mode(0); mode <= m6502.Relative; mode++ {
			if mn.modes[mode] < 0 {
				continue
			}
			text, _ := sampleOperand(mode, 0)
			line := " " + name + " " + text
			n++
			lines = append(lines, line)
			if skip[n] {
				continue
			}
			sb.WriteString(line + "\n")
		}
	}
	return sb.String(), lines
}

// TestParityOpcodes assembles one line per mnemonic name and addressing
// mode with the real assemblers and with zpasm. Names an assembler does not
// know are left out.
func TestParityOpcodes(t *testing.T) {
	for _, tc := range []struct {
		d    Dialect
		tool string
	}{{ACME, "acme"}, {Tass64, "64tass"}} {
		tc := tc
		t.Run(tc.tool, func(t *testing.T) {
			tool := findTool(t, tc.tool)
			if tool == "" {
				t.Skipf("%s is not installed", tc.tool)
			}
			dir := t.TempDir()
			skip := map[int]bool{}
			var want []byte
			var okRun bool
			var src string
			for try := 0; try < 400; try++ {
				var lines []string
				src, lines = opcodeSource(tc.d, skip)
				_ = lines
				// line numbers refer to the file: recompute by rebuilding with
				// skip applied to the generated line index
				if err := os.WriteFile(filepath.Join(dir, "o.asm"), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				out := filepath.Join(dir, "o.prg")
				var cmd *exec.Cmd
				if tc.d == ACME {
					cmd = exec.Command(tool, "--format", "cbm", "-o", out, "o.asm")
				} else {
					cmd = exec.Command(tool, "--cbm-prg", "-o", out, "o.asm")
				}
				cmd.Dir = dir
				msg, err := cmd.CombinedOutput()
				if err == nil && !strings.Contains(string(msg), "Label name not in leftmost") && !strings.Contains(string(msg), "label not on left side") {
					want, _ = os.ReadFile(out)
					okRun = true
					break
				}
				bad := failedLines(string(msg))
				if try == 399 {
					t.Logf("last message:\n%s", msg)
				}
				if len(bad) == 0 {
					t.Fatalf("%s failed without a line number:\n%s", tc.tool, msg)
				}
				// map source line numbers back to generated line indexes
				idx := generatedIndexes(src, tc.d, skip)
				for _, l := range bad {
					if g, ok := idx[l]; ok {
						skip[g] = true
					}
				}
			}
			if !okRun {
				t.Fatal("could not get the tool to assemble the opcode file")
			}
			t.Logf("%s rejects %d of the generated lines", tc.tool, len(skip))
			os.WriteFile("/tmp/zp/opc_"+tc.tool+".asm", []byte(src), 0o644)
			res := Assemble(Options{Dialect: tc.d, Entry: "o.asm", Files: MapSource{"o.asm": src}})
			if !res.OK() {
				t.Fatalf("zpasm errors:\n%s", diagText(res))
			}
			if got := res.PRG(); !bytes.Equal(got, want) {
				t.Fatalf("output differs from %s\n%s", tc.tool, hexDiff(got, want))
			}
		})
	}
}

// failedLines extracts line numbers from assembler error messages.
func failedLines(msg string) []int {
	var out []int
	for _, l := range strings.Split(msg, "\n") {
		if i := strings.Index(l, ", line "); i >= 0 && (strings.HasPrefix(l, "Error") || strings.Contains(l, "Label name not in leftmost")) {
			rest := l[i+len(", line "):]
			j := 0
			for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
				j++
			}
			if n, err := strconv.Atoi(rest[:j]); err == nil {
				out = append(out, n)
			}
			continue
		}
		// 64tass: file:line:col: error
		parts := strings.SplitN(l, ":", 4)
		if len(parts) == 4 && (strings.Contains(parts[3], "error") || strings.Contains(parts[3], "label not on left")) || len(parts) >= 3 && strings.HasPrefix(strings.TrimSpace(parts[2]), "error") {
			if n, err := strconv.Atoi(parts[1]); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

// generatedIndexes maps line numbers of the generated file to the index of
// the generated line (opcodeSource numbering).
func generatedIndexes(src string, d Dialect, skip map[int]bool) map[int]int {
	idx := map[int]int{}
	header := 1
	if d == Tass64 {
		header = 2
	}
	line := header
	n := 2
	for _, name := range opcodeNames() {
		mn := mnTable[name]
		for mode := m6502.Mode(0); mode <= m6502.Relative; mode++ {
			if mn.modes[mode] < 0 {
				continue
			}
			n++
			if skip[n] {
				continue
			}
			line++
			idx[line] = n
		}
	}
	return idx
}
