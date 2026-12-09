package zpasm

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/m6502"
)

// acme45Line writes an instruction of the 45GS02 tables in ACME's "m65"
// syntax with fixed operands ($12, $1234, branches to themselves).
func acme45Line(o *m6502.Opcode) string {
	mn := strings.ToLower(o.Mnemonic)
	switch o.Mode {
	case m6502.Implied, m6502.Accumulator:
		return mn
	case m6502.Immediate:
		return mn + " #$12"
	case m6502.ImmediateWord:
		return mn + " #$1234"
	case m6502.ZeroPage:
		return mn + " $12"
	case m6502.ZeroPageX:
		return mn + " $12,x"
	case m6502.ZeroPageY:
		return mn + " $12,y"
	case m6502.Absolute:
		return mn + " $1234"
	case m6502.AbsoluteX:
		return mn + " $1234,x"
	case m6502.AbsoluteY:
		return mn + " $1234,y"
	case m6502.Indirect:
		return mn + " ($1234)"
	case m6502.IndirectAbsX:
		return mn + " ($1234,x)"
	case m6502.IndirectX:
		return mn + " ($12,x)"
	case m6502.IndirectY:
		return mn + " ($12),y"
	case m6502.IndirectZP:
		return mn + " ($12)"
	case m6502.IndirectZPZ:
		return mn + " ($12),z"
	case m6502.StackIndirectY:
		return mn + " ($12,sp),y"
	case m6502.Relative, m6502.RelativeWord:
		return mn + " *"
	case m6502.ZeroPageRelative:
		return mn + " $12,*"
	case m6502.FlatIndirectZ:
		return mn + " [$12],z"
	case m6502.FlatIndirect:
		return mn + " [$12]"
	}
	return "; ?"
}

// all45 lists every 45GS02 instruction of the tables, single and prefixed.
// ACME 0.97 does not know BITQ and ASRQ; skip leaves them out.
func all45(skip map[string]bool) []*m6502.Opcode {
	var out []*m6502.Opcode
	for i := range m6502.Opcodes45GS02 {
		out = append(out, &m6502.Opcodes45GS02[i])
	}
	for i := range m6502.Prefixed45GS02 {
		o := &m6502.Prefixed45GS02[i]
		if !skip[o.Mnemonic] {
			out = append(out, o)
		}
	}
	return out
}

func source45(ops []*m6502.Opcode) string {
	var b strings.Builder
	b.WriteString("!cpu m65\n*=$2000\n")
	for _, o := range ops {
		b.WriteString(" " + acme45Line(o) + "\n")
	}
	return b.String()
}

// expected45 is the bytes of the instructions of source45, from the tables.
func expected45(ops []*m6502.Opcode) []byte {
	out := []byte{0x00, 0x20}
	pc := 0x2000
	for _, o := range ops {
		ins := append(m6502.PrefixBytes(o.Prefix), o.Code)
		switch o.Mode {
		case m6502.Immediate, m6502.ZeroPage, m6502.ZeroPageX, m6502.ZeroPageY, m6502.IndirectX, m6502.IndirectY,
			m6502.IndirectZP, m6502.IndirectZPZ, m6502.StackIndirectY, m6502.FlatIndirectZ, m6502.FlatIndirect:
			ins = append(ins, 0x12)
		case m6502.ImmediateWord, m6502.Absolute, m6502.AbsoluteX, m6502.AbsoluteY, m6502.Indirect, m6502.IndirectAbsX:
			ins = append(ins, 0x34, 0x12)
		case m6502.Relative:
			ins = append(ins, 0xfe)
		case m6502.RelativeWord:
			ins = append(ins, 0xfe, 0xff)
		case m6502.ZeroPageRelative:
			ins = append(ins, 0x12, 0xfd)
		}
		out = append(out, ins...)
		pc += len(ins)
	}
	return out
}

func TestZpasm45GS02AllOpcodes(t *testing.T) {
	ops := all45(nil)
	src := source45(ops)
	r := Assemble(Options{Dialect: ACME, Entry: "m.asm", Files: MapSource{"m.asm": src}})
	if !r.OK() {
		t.Fatalf("errors: %v", r.Diagnostics)
	}
	want := expected45(ops)
	if !bytes.Equal(r.PRG(), want) {
		for i := range min(len(r.PRG()), len(want)) {
			if r.PRG()[i] != want[i] {
				t.Fatalf("byte %d: got %02x, want %02x", i, r.PRG()[i], want[i])
			}
		}
		t.Fatalf("length %d, want %d", len(r.PRG()), len(want))
	}
	// The disassembler reads it back, one line per instruction.
	ins := m6502.DisassembleCPU(m6502.M45GS02, r.PRG()[2:], 0x2000, len(ops)+1, nil, nil)
	if len(ins) != len(ops) {
		t.Fatalf("disassembled %d instructions, want %d", len(ins), len(ops))
	}
	for i, in := range ins {
		if in.Op.Mnemonic != ops[i].Mnemonic || in.Op.Mode != ops[i].Mode {
			t.Errorf("%04x: disassembled %s (mode %d), want %s (mode %d): %s", in.Addr, in.Op.Mnemonic, in.Op.Mode, ops[i].Mnemonic, ops[i].Mode, in.Text)
		}
	}
}

// TestZpasm45GS02ParityACME assembles every 45GS02 instruction that ACME
// 0.97 knows with the real ACME and zpasm and compares the bytes.
func TestZpasm45GS02ParityACME(t *testing.T) {
	tool := findTool(t, "acme")
	if tool == "" {
		t.Skip("acme is not installed")
	}
	ops := all45(map[string]bool{"BITQ": true, "ASRQ": true})
	src := source45(ops)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.asm"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	ext, msg, ok := runExternal(t, ACME, tool, dir, "m.asm")
	if !ok {
		t.Fatalf("acme: %s", msg)
	}
	r := Assemble(Options{Dialect: ACME, Entry: "m.asm", Files: MapSource{"m.asm": src}})
	if !r.OK() {
		t.Fatalf("errors: %v", r.Diagnostics)
	}
	if !bytes.Equal(ext, r.PRG()) {
		t.Fatalf("zpasm and acme differ:\n%s", firstDiff(ext, r.PRG()))
	}
}

func firstDiff(a, b []byte) string {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return fmt.Sprintf("byte %d: acme %02x, zpasm %02x", i, a[i], b[i])
		}
	}
	return fmt.Sprintf("lengths %d and %d", len(a), len(b))
}

func TestZpasm45GS02Errors(t *testing.T) {
	cases := []struct{ cpu, line, want string }{
		{"m65\n!cpu 6502", " ldz #1", "is a 45GS02 instruction"},
		{"m65", " nop", "write EOM"},
		{"m65", " lax $12", "undocumented NMOS 6502 opcode"},
		{"m65", " ldq #1", "illegal addressing mode"},
	}
	for _, c := range cases {
		src := "!cpu " + c.cpu + "\n*=$2000\n" + c.line + "\n"
		r := Assemble(Options{Dialect: ACME, Entry: "m.asm", Files: MapSource{"m.asm": src}})
		if r.OK() || !strings.Contains(fmt.Sprint(r.Diagnostics), c.want) {
			t.Errorf("%s / %s: errors %v, want %q", c.cpu, c.line, r.Diagnostics, c.want)
		}
	}
	// The machine's CPU without a directive.
	r := Assemble(Options{Dialect: ACME, Entry: "m.asm", CPU: m6502.M45GS02, Files: MapSource{"m.asm": "*=$2000\n ldq [$12]\n lbne *\n"}})
	if !r.OK() || !bytes.Equal(r.PRG(), []byte{0x00, 0x20, 0x42, 0x42, 0xea, 0xb2, 0x12, 0xd3, 0xfe, 0xff}) {
		t.Errorf("CPU option: %x %v", r.PRG(), r.Diagnostics)
	}
}
