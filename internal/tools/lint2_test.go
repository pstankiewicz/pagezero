package tools

import (
	"testing"

	"pagezero/internal/debuginfo"
	"pagezero/internal/zpasm"
)

const lintBinSrc = `* = $1000
loop    lda $2010,x
        sta $d020
        lda ($fb),y
        dex
        bne loop
        jsr tiny
        rts
tiny    inc $d021
        rts
unused  nop
`

func TestLintBinaryMatchesBuiltIn(t *testing.T) {
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": lintBinSrc}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/work", Dir: "/work"})
	for _, it := range r.Items {
		b.AddLine(debuginfo.Line{File: "/work/a.asm", Line: it.Line, Start: uint32(it.Addr), End: uint32(it.Addr + len(it.Bytes)), Data: it.Kind != zpasm.ItemInstr})
	}
	for _, l := range r.Labels {
		b.AddSymbol(debuginfo.Symbol{Name: l.Name, Addr: uint16(l.Value)})
	}
	want := codes(Lint(r))
	got := codes(LintBinary(r.PRG(), b.Info(), nil))
	if len(want) == 0 || len(got) != len(want) {
		t.Fatalf("binary %v, built-in %v", got, want)
	}
	for k, v := range want {
		if len(got[k]) != len(v) {
			t.Errorf("%s: %v vs %v", k, got[k], v)
		}
	}
	// the source filter drops lines that do not start with an instruction
	none := LintBinary(r.PRG(), b.Info(), func(string, int) bool { return false })
	if len(none) != 0 {
		t.Fatalf("filter ignored: %v", none)
	}
}

func TestLineStartsInstruction(t *testing.T) {
	for line, want := range map[string]bool{
		"        lda #1":    true,
		"loop   lda #1":     true,
		"loop:  LDA #1":     true,
		"        !byte 1,2": false,
		"        .byte 1":   false,
		"; lda":             false,
		"":                  false,
		"label":             false,
	} {
		if got := LineStartsInstruction(line); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func TestUnusedLabels(t *testing.T) {
	files := map[string]string{
		"a.asm": "start  jsr used\r\n       jmp *\r\nused   rts\r\nnever  nop ; never\r\nlocal_ok: lda #1\r\n.loc   nop\r\nCONST = 5\r\n  lda #CONST\r\nmsg    .text \"start of never\"\r\n",
		"b.asm": "other  jmp local_ok\n",
	}
	read := func(f string) (string, bool) { s, ok := files[f]; return s, ok }
	got := UnusedLabels([]string{"a.asm", "b.asm", "missing.asm"}, read)
	names := map[string]bool{}
	for _, f := range got {
		if f.Code != LintUnusedLabel || f.Line == 0 {
			t.Fatalf("%+v", f)
		}
		names[f.Args[0]] = true
	}
	for _, n := range []string{"never", "start", "other", "msg"} {
		if !names[n] {
			t.Errorf("%s not reported: %v", n, names)
		}
	}
	for _, n := range []string{"used", "local_ok", "CONST", ".loc"} {
		if names[n] {
			t.Errorf("%s reported", n)
		}
	}
}
