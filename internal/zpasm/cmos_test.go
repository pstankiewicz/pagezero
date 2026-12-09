package zpasm

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/m6502"
)

// cmosBody uses every addressing mode the 65C02 adds and its new
// instructions, in a syntax ACME and 64tass share.
const cmosBody = `
start
	stz $10
	stz $10,x
	stz $1234
	stz $1234,x
	bra start
	phx
	phy
	plx
	ply
	tsb $20
	trb $1234
	inc
	dec
	bit #$80
	bit $10,x
	bit $1234,x
	lda ($30)
	sta ($30)
	ora ($31)
	jmp ($1234,x)
	jmp ($1234)
	lda $12
	rts
`

const cmosWant = "64 10 74 10 9c 34 12 9e 34 12 80 f4 da 5a fa 7a 04 20 1c 34 12 1a 3a 89 80 34 10 3c 34 12 b2 30 92 30 12 31 7c 34 12 6c 34 12 a5 12 60"

func hexBytes(b []byte) string {
	const digits = "0123456789abcdef"
	var sb strings.Builder
	for i, c := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteByte(digits[c>>4])
		sb.WriteByte(digits[c&15])
	}
	return sb.String()
}

func cmosSource(d Dialect, cpuLine string) string {
	org := "* = $1000\n"
	body := cmosBody
	if d == Tass64 { // 64tass writes the accumulator, ACME does not
		body = strings.Replace(body, "\tinc\n\tdec\n", "\tinc a\n\tdec a\n", 1)
	}
	return cpuLine + org + body
}

// The machine's CPU (Options.CPU) makes the 65C02's instructions assemble
// without a directive, in both dialects.
func TestAssemble65C02(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64} {
		r := Assemble(Options{Dialect: d, Entry: "a.asm", Files: MapSource{"a.asm": cmosSource(d, "")}, CPU: m6502.CMOS65C02})
		if len(r.Diagnostics) > 0 {
			t.Fatalf("%v: %v", d, r.Diagnostics)
		}
		if got := hexBytes(r.Image()); got != cmosWant {
			t.Errorf("%v:\n got %s\nwant %s", d, got, cmosWant)
		}
	}
}

// The gutter's cycles are the 65C02's: JMP (abs) takes 6, BRA 3+.
func TestAssemble65C02Cycles(t *testing.T) {
	src := "* = $1000\n\tjmp ($1234)\n\tbra *\n\tstz $10\n\tasl $1234,x\n\tbbr0 $10,*\n\trmb7 $10\n"
	r := Assemble(Options{Dialect: ACME, Entry: "a.asm", Files: MapSource{"a.asm": src}, CPU: m6502.W65C02})
	if len(r.Diagnostics) > 0 {
		t.Fatal(r.Diagnostics)
	}
	var got []string
	for i := range r.Items {
		got = append(got, r.Items[i].Mnemonic+" "+r.Items[i].CyclesText())
	}
	want := "JMP 6,BRA 3+,STZ 3,ASL 6+,BBR0 5+,RMB7 5"
	if strings.Join(got, ",") != want {
		t.Errorf("%v, want %s", got, want)
	}
	if g := hexBytes(r.Image()); g != "6c 34 12 80 fe 64 10 1e 34 12 0f 10 fd 77 10" {
		t.Errorf("bytes %s", g)
	}
}

// Directives switch the CPU; the NMOS 6502 refuses the 65C02's words with
// a hint, and the 65C02 refuses the undocumented NMOS opcodes and (without
// w65c02) the WDC bit instructions.
func TestCPUDirectives(t *testing.T) {
	ok := []struct {
		d   Dialect
		src string
	}{
		{ACME, "!cpu 65c02\n* = $1000\n\tstz $10\n"},
		{Tass64, "\t.cpu \"65c02\"\n* = $1000\n\tstz $10\n"},
		{ACME, "!cpu w65c02\n* = $1000\n\tsmb3 $10\n\twai\n"},
	}
	for _, c := range ok {
		r := Assemble(Options{Dialect: c.d, Entry: "a.asm", Files: MapSource{"a.asm": c.src}})
		if len(r.Diagnostics) > 0 {
			t.Errorf("%q: %v", c.src, r.Diagnostics)
		}
	}
	bad := []struct {
		src  string
		cpu  m6502.Variant
		want string
	}{
		{"* = $1000\n\tlda #0 ; for the 65c02 later\n\tstz $10\n", m6502.NMOS6502, "is a 65C02 instruction"},
		{"* = $1000\n\tlax $10\n", m6502.CMOS65C02, "the 65C02 does not have it"},
		{"* = $1000\n\trmb0 $10\n", m6502.CMOS65C02, "needs the WDC 65C02"},
		{"!cpu 65816\n* = $1000\n\tnop\n", m6502.NMOS6502, "zpasm supports"},
	}
	for _, c := range bad {
		r := Assemble(Options{Dialect: ACME, Entry: "a.asm", Files: MapSource{"a.asm": c.src}, CPU: c.cpu})
		if len(r.Diagnostics) == 0 || !strings.Contains(r.Diagnostics[0].Message, c.want) {
			t.Errorf("%q: %v", c.src, r.Diagnostics)
		}
	}
}

// A C64 source that never names the 65C02 keeps "stz" and "bra" as labels.
func TestNMOSKeepsCMOSWordsAsLabels(t *testing.T) {
	src := "* = $1000\nbra\n\tjmp bra\nstz = 5\n\tlda #stz\n"
	r := Assemble(Options{Dialect: ACME, Entry: "a.asm", Files: MapSource{"a.asm": src}})
	if len(r.Diagnostics) > 0 {
		t.Fatal(r.Diagnostics)
	}
	if g := hexBytes(r.Image()); g != "4c 00 10 a9 05" {
		t.Errorf("bytes %s", g)
	}
}

// The real ACME and 64tass, when installed, agree on the bytes (their
// 65C02 modes: ACME --cpu 65c02, 64tass --m65c02).
func TestAssemble65C02RealTools(t *testing.T) {
	for _, c := range []struct {
		d     Dialect
		tool  string
		flags []string
	}{
		{ACME, "acme", []string{"--cpu", "65c02", "--format", "cbm"}},
		{Tass64, "64tass", []string{"--m65c02", "-q", "--cbm-prg"}},
	} {
		tool := findTool(t, c.tool)
		if tool == "" {
			t.Logf("%s not installed", c.tool)
			continue
		}
		dir := t.TempDir()
		src := cmosSource(c.d, "")
		if err := os.WriteFile(filepath.Join(dir, "a.asm"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "a.prg")
		cmd := exec.Command(tool, append(c.flags, "-o", out, "a.asm")...)
		cmd.Dir = dir
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", c.tool, err, msg)
		}
		b, err := os.ReadFile(out)
		if err != nil || len(b) < 2 {
			t.Fatal(err)
		}
		r := Assemble(Options{Dialect: c.d, Entry: "a.asm", Files: MapSource{"a.asm": src}, CPU: m6502.CMOS65C02})
		if !bytes.Equal(b[2:], r.Image()) {
			t.Errorf("%s:\n real %s\nzpasm %s", c.tool, hexBytes(b[2:]), hexBytes(r.Image()))
		}
	}
}
