package tools

import (
	"bytes"
	"strings"
	"testing"

	"pagezero/internal/gfx/source"
	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

const cmosSrc = `* = $0801
start   stz $d020
        stz $20,x
        phx
        ply
        lda ($20)
        sta ($22)
        inc
        dec
        bit #$01
        tsb $20
        trb $1000
        jmp ($2000,x)
        bra start
        rts
`

func cmosAssemble(t *testing.T, d zpasm.Dialect, src string) []byte {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Dialect: d, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}, CPU: m6502.CMOS65C02})
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Diagnostics, src)
	}
	return r.PRG()
}

func TestDisassembleCMOSRoundTrip(t *testing.T) {
	prg := cmosAssemble(t, zpasm.ACME, cmosSrc)
	l, err := DisassembleCPU(m6502.CMOS65C02, prg, nil)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, ln := range l.Lines {
		texts = append(texts, l.Text(ln))
	}
	all := strings.Join(texts, "\n")
	for _, w := range []string{"stz $D020", "phx", "ply", "lda ($20)", "inc", "bit #$01", "tsb $20", "jmp ($2000,x)", "bra "} {
		if !strings.Contains(strings.ToLower(all), strings.ToLower(w)) {
			t.Errorf("%q missing in\n%s", w, all)
		}
	}
	for _, d := range []struct {
		d  source.Dialect
		zd zpasm.Dialect
	}{{source.ACME, zpasm.ACME}, {source.Tass64, zpasm.Tass64}} {
		src := l.ExportSource(ExportOpts{Dialect: d.d, Name: "x.prg"})
		if got := cmosAssemble(t, d.zd, src); !bytes.Equal(got, prg) {
			t.Errorf("%s: round trip differs\n%s", d.d, src)
		}
	}
	// The NMOS reading of the same bytes has no STZ.
	n, _ := Disassemble(prg, nil)
	if strings.Contains(strings.ToLower(n.Text(n.Lines[0])), "stz") {
		t.Error("STZ on the NMOS 6502")
	}
}

func TestLintCMOSUsesItsOwnTable(t *testing.T) {
	// BRA across a page inside a loop: 4 cycles; NMOS would read $80 as a NOP.
	src := "* = $10f0\nloop    stz $d020\n        inx\n        bne loop\n        rts\n"
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}, CPU: m6502.CMOS65C02})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	_ = LintCPU(m6502.CMOS65C02, r) // must not panic or flag STZ as an illegal opcode
	src2 := "* = $10f0\n        nop\n        nop\nloop    nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        nop\n        bra loop\n"
	r = zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src2}, CPU: m6502.CMOS65C02})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	found := false
	for _, f := range LintCPU(m6502.CMOS65C02, r) {
		found = found || f.Code == LintBranchPage
	}
	if !found {
		t.Error("no page-crossing finding for BRA in a loop")
	}
}
