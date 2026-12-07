package langedit

import (
	"strings"
	"testing"

	"pagezero/internal/lang/asm"
)

func asmProvFor(asmName, lang string) Provider {
	return For("asm", Env{Suffix: ".asm", Assembler: func() string { return asmName }, Lang: func() string { return lang }})
}

func TestHoverOnDirectiveShowsReferencePage(t *testing.T) {
	src := "!to \"a.prg\",cbm\n* = $c000\n  lda #1\n!byte 1,2\n"
	p := asmProvFor("acme", "en")
	b := buf(src)
	md := hoverOf(t, p, b, at(src, "!byte", 2))
	contains(t, md, "!byte")
	if strings.Contains(md, "Example") {
		t.Errorf("hover has the example: %q", md)
	}
	// "* =" opens the origin page, on the star.
	contains(t, hoverOf(t, p, b, at(src, "* =", 0)), "program counter")
	pl := asmProvFor("acme", "pl")
	contains(t, hoverOf(t, pl, b, at(src, "* =", 0)), "licznik programu")
}

func TestDASMDirectivesInCompletion(t *testing.T) {
	if got := asm.Directives(asm.DialectDASM); len(got) < 20 || got[0] == "!to" {
		t.Fatalf("dasm list: %v", got)
	}
	p := asmProvFor("dasm", "en")
	src := "  processor 6502\n  org $1001\n  lda #1\n"
	c, ok := p.Complete(buf(src), len(src))
	if !ok {
		t.Fatal("no completion")
	}
	found := false
	for _, it := range c.Items {
		if it.Label == "subroutine" {
			found = true
		}
	}
	if !found {
		t.Error("DASM completion lacks subroutine")
	}
}
