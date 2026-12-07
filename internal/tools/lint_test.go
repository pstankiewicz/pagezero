package tools

import (
	"testing"

	"pagezero/internal/zpasm"
)

func lintSrc(t *testing.T, src string) []Finding {
	t.Helper()
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": src}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	return Lint(r)
}

func codes(fs []Finding) map[string][]int {
	m := map[string][]int{}
	for _, f := range fs {
		m[f.Code] = append(m[f.Code], f.Line)
	}
	return m
}

func TestLintLoop(t *testing.T) {
	src := `* = $1000
loop    lda $2010,x
        sta $d020
        lda ($fb,x)
        lda ($fb),y
        inc $2000,x
        dex
        bne loop
        lda $3010,x
        jsr tiny
        nop
        rts
tiny    inc $d021
        rts
`
	m := codes(lintSrc(t, src))
	if len(m[LintIndexPage]) != 1 || m[LintIndexPage][0] != 2 {
		t.Errorf("index page %v", m)
	}
	if len(m[LintSlowMode]) != 2 || len(m[LintRMWIndexed]) != 1 {
		t.Errorf("slow %v", m)
	}
	if len(m[LintTailCall]) != 0 || len(m[LintInline]) != 0 {
		t.Errorf("outside the loop %v", m)
	}
}

func TestLintBranchPageAndTail(t *testing.T) {
	src := `* = $10F0
loop    nop
        nop
        !fill 8, $ea
        dex
        bne loop
        jsr far
        rts
        * = $1200
far     rts
`
	// the backward branch at $10FD..: target $10F0 is in the same page: no hit
	m := codes(lintSrc(t, src))
	if len(m[LintBranchPage]) != 0 {
		t.Errorf("same page %v", m)
	}
	if len(m[LintTailCall]) != 1 {
		t.Errorf("tail %v", m)
	}
	src2 := `* = $10F8
loop    !fill 4, $ea
        dex
        bne loop
        * = $10FA
`
	_ = src2
	src3 := `* = $1000
        jmp go
        !fill 240, $ea
go      nop
loop    !fill 2, $ea
        dex
        bne loop
        rts
`
	if m := codes(lintSrc(t, src3)); len(m[LintBranchPage]) != 0 {
		t.Errorf("%v", m)
	}
	// a loop that spans a page: the backward branch lands on the previous page
	src4 := `* = $10F0
loop    nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        nop
        dex
        bne loop
        rts
`
	if m := codes(lintSrc(t, src4)); len(m[LintBranchPage]) != 1 {
		t.Errorf("crossing %v", m)
	}
}

func TestLintRasterInline(t *testing.T) {
	src := `* = $1000
irq     lda $2010,y
        jsr tiny
        lsr $d019
        pla
        rti
tiny    inc $d021
        rts
other   lda $2010,y
`
	m := codes(lintSrc(t, src))
	if len(m[LintIndexPage]) != 1 || m[LintIndexPage][0] != 2 {
		t.Errorf("raster index %v", m)
	}
	if len(m[LintInline]) != 1 {
		t.Errorf("inline %v", m)
	}
}
