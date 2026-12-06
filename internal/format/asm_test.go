package format

import (
	"strings"
	"testing"
)

func TestAsmAlign(t *testing.T) {
	in := "start lda #$01 ; set\n\tsta $d020;border\nloop:\n  jmp loop\n; comment only\n* = $c000\nborder = $d020\n\tlda #';' ; semi\n"
	want := "start   lda     #$01            ; set\n        sta     $d020           ;border\nloop:\n        jmp     loop\n; comment only\n* = $c000\nborder = $d020\n        lda     #';'            ; semi\n"
	got := string(Asm([]byte(in), DefaultAsm))
	if got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestAsmIdempotent(t *testing.T) {
	srcs := []string{
		"a lda #1 ; x\n  .byte 1,2, \"a;b\" ; c\nverylonglabelname_here lda #1\n",
		"/* block\n lda #1\n*/\n  lda #2\n",
		"\tlda #1\r\n\trts\r\n",
		"!pet \"x\"\n+mac 1\n  +mac 2 ; c\n lda\t#1\t;c\n",
		"  dc.b $01 ; dasm\nlab   subroutine\n",
	}
	for _, d := range []string{"", "acme", "kickass", "dasm"} {
		for _, src := range srcs {
			o := DefaultAsm
			o.Dialect = d
			once := Asm([]byte(src), o)
			twice := Asm(once, o)
			if string(once) != string(twice) {
				t.Errorf("%s: not idempotent:\n%q\n%q", d, once, twice)
			}
		}
	}
}

func TestAsmKeepsMeaning(t *testing.T) {
	// Fields are only moved, never rewritten.
	src := "lab: lda #\"x y\" ;c;d\n lda ( $10 ) , y\n"
	got := string(Asm([]byte(src), DefaultAsm))
	for _, frag := range []string{`#"x y"`, ";c;d", "( $10 ) , y"} {
		if !strings.Contains(got, frag) {
			t.Errorf("%q lost from %q", frag, got)
		}
	}
	// Column 0 mnemonics and unterminated strings stay as written.
	for _, keep := range []string{"lda #1\n", ".byte \"abc\n", "  lda #\"x\n"} {
		if got := string(Asm([]byte(keep), DefaultAsm)); got != keep && !strings.HasPrefix(keep, "  ") {
			t.Errorf("%q changed to %q", keep, got)
		}
	}
	if got := string(Asm([]byte("  lda #\"x\n"), DefaultAsm)); got != "  lda #\"x\n" {
		t.Errorf("unterminated string line changed: %q", got)
	}
}

func TestAsmLabelStaysInColumnZero(t *testing.T) {
	got := string(Asm([]byte("x lda #1\n lda #2\n"), DefaultAsm))
	lines := strings.Split(got, "\n")
	if lines[0][0] != 'x' || lines[1][0] != ' ' {
		t.Fatalf("columns changed: %q", got)
	}
}
