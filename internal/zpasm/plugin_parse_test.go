package zpasm

// Cases ported from tests/c64_asm/test_parse.py of the c64_asm plugin of
// C64 Studio for Untitled 3000 (MIT License, Copyright (c) 2026 Marcin
// Staniszczak and contributors). The plugin reads lines for the editor; here
// the same lines go through the assembler and its Items, which carry the
// addressing mode (as the opcode), the cycles and the size.

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"pagezero/internal/m6502"
)

// The plugin's SRC, without the KickAssembler-only lines (BasicUpstart2, a
// mnemonic at column 0 after a label-free line is fine for ACME).
const parityParseSrc = `; demo
*=$0801
BORDER = $d020
zp = $fb
screen = $0400 + 40*2
start:  sei
        lda #$00      ; black
        sta BORDER
loop    inc $d021
        lda (zp),y
        sta screen,x
        ldx zp
        bne loop
        !byte 1,2
        !text "hi;"
.loop2: rts
lda #1
        jmp ($fffc)
        asl
        lsr a
`

// test_constants_and_labels
func TestParityConstantsAndLabels(t *testing.T) {
	r := one(t, ACME, parityParseSrc)
	mustOK(t, r)
	val := map[string]int64{}
	line := map[string]int{}
	for _, l := range r.Labels {
		val[l.Name] = l.Value
		line[l.Name] = l.Line
	}
	for name, want := range map[string]int64{"BORDER": 0xD020, "zp": 0xFB, "screen": 0x0400 + 80} {
		if val[name] != want {
			t.Errorf("%s = %#x, want %#x", name, val[name], want)
		}
	}
	// the plugin numbers lines from 0; these are 1-based
	for name, want := range map[string]int{"start": 6, "loop": 9} {
		if line[name] != want {
			t.Errorf("%s defined on line %d, want %d", name, line[name], want)
		}
	}
	if _, ok := val[".loop2"]; !ok {
		t.Errorf("the local label .loop2 is missing: %v", val)
	}
}

// test_instructions: mnemonic, addressing mode (through the opcode), cycles
// and size of each line.
func TestParityInstructions(t *testing.T) {
	r := one(t, ACME, parityParseSrc)
	mustOK(t, r)
	for _, c := range []struct {
		line   int // 1-based
		mnem   string
		mode   m6502.Mode
		cycles string
		size   int
	}{
		{6, "SEI", m6502.Implied, "2", 1},
		{7, "LDA", m6502.Immediate, "2", 2},
		{8, "STA", m6502.Absolute, "4", 3},
		{9, "INC", m6502.Absolute, "6", 3},
		{10, "LDA", m6502.IndirectY, "5+", 2},
		{11, "STA", m6502.AbsoluteX, "5", 3},
		{12, "LDX", m6502.ZeroPage, "3", 2}, // zp = $fb: zero page
		{13, "BNE", m6502.Relative, "2+", 2},
		{16, "RTS", m6502.Implied, "6", 1},
		{17, "LDA", m6502.Immediate, "2", 2}, // at column 0
		{18, "JMP", m6502.Indirect, "5", 3},
		{19, "ASL", m6502.Accumulator, "2", 1},
		{20, "LSR", m6502.Accumulator, "2", 1},
	} {
		items := r.ItemsAt("main.asm", c.line)
		if len(items) != 1 {
			t.Errorf("line %d: %d items", c.line, len(items))
			continue
		}
		it := items[0]
		op := m6502.Lookup(it.Opcode)
		if it.Mnemonic != c.mnem || op.Mode != c.mode || it.CyclesText() != c.cycles || len(it.Bytes) != c.size {
			t.Errorf("line %d: %s mode %v cycles %s size %d; want %s %v %s %d",
				c.line, it.Mnemonic, op.Mode, it.CyclesText(), len(it.Bytes), c.mnem, c.mode, c.cycles, c.size)
		}
	}
	// !text "hi;": the string keeps its ; (a string of two letters in !byte
	// is an error in ACME and in zpasm: differs from the plugin's colour case)
	items := r.ItemsAt("main.asm", 15)
	if len(items) != 1 || items[0].Kind != ItemData || !bytes.Equal(items[0].Bytes, []byte{'h', 'i', ';'}) {
		t.Errorf("!text line: %+v", items)
	}
}

// test_value: expressions through an assignment
func TestParityValue(t *testing.T) {
	for _, c := range []struct {
		expr string
		want int64
		ok   bool
	}{
		{"$ff", 255, true},
		{"%1010", 10, true},
		{"42", 42, true},
		{"'a'", 97, true},
		{"<$1234", 0x34, true},
		{">$1234", 0x12, true},
		{"BORDER+1", 0xD021, true},
		{"(2+3)*4", 20, true},
		{"$10-1", 15, true},
		{"nope", 0, false},
		{"", 0, false},
	} {
		r := one(t, ACME, "BORDER = $d020\nX = "+c.expr+"\n")
		if !c.ok {
			if r.OK() {
				t.Errorf("%q: assembled", c.expr)
			}
			continue
		}
		var got int64 = -1
		for _, l := range r.Labels {
			if l.Name == "X" {
				got = l.Value
			}
		}
		if !r.OK() || got != c.want {
			t.Errorf("%q = %d (ok %v), want %d\n%s", c.expr, got, r.OK(), c.want, diagText(r))
		}
	}
}

// test_modes: the addressing mode picked for an operand
func TestParityModes(t *testing.T) {
	for _, c := range []struct {
		line string
		want []byte // nil: an error
	}{
		{"lda $10,x", []byte{0xB5, 0x10}},
		{"lda $1000,x", []byte{0xBD, 0x00, 0x10}},
		{"ldx $10,y", []byte{0xB6, 0x10}},
		{"lda $10,y", []byte{0xB9, 0x10, 0x00}}, // no zp,Y for LDA
		{"stx unknown\nunknown = $1234", []byte{0x8E, 0x34, 0x12}},
		{"jmp label\nlabel = $2000", []byte{0x4C, 0x00, 0x20}},
		{"lda ($20,x)", []byte{0xA1, 0x20}},
		{"inx", []byte{0xE8}},
		{"sta #1", nil},
		// a bare "xyz" is a label, not an unknown mnemonic as in the plugin's
		// addressing_mode (differs by design); with an operand it is an error
		{"xyz #1,", nil},
	} {
		r := one(t, ACME, "* = $0800\n"+c.line+"\n")
		if c.want == nil {
			if r.OK() {
				t.Errorf("%q assembled", c.line)
			}
			continue
		}
		if !r.OK() || !bytes.Equal(r.Image(), c.want) {
			t.Errorf("%q: %x (ok %v), want %x", c.line, r.Image(), r.OK(), c.want)
		}
	}
}

// test_long_runs_of_spaces_parse_in_linear_time
func TestParityLongRunsOfSpaces(t *testing.T) {
	const n = 200000
	sp := strings.Repeat(" ", n)
	start := time.Now()
	for _, text := range []string{"A =" + sp + "x" + sp, "* =" + sp, "A" + sp, sp + "="} {
		one(t, ACME, text+"\n")
		one(t, Tass64, text+"\n")
	}
	r := one(t, ACME, "BORDER = $d020   \n")
	mustOK(t, r)
	if len(r.Labels) != 1 || r.Labels[0].Name != "BORDER" || r.Labels[0].Value != 0xD020 {
		t.Errorf("labels %+v", r.Labels)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %s", d)
	}
}
