package helpref

import (
	"strings"
	"testing"
)

func TestHasOrigin(t *testing.T) {
	yes := []string{"* = $c000\n", "*=$0801", "  org $c000", ".org $c000", ".pc = $0801 \"x\"", "start org $c000", "; c\n\t* = $c000", "BasicUpstart2(main)"}
	no := []string{"", "lda #1\n", "; * = $c000\n", "skip rts\n", "        inc lo\n        bne skip\n", "* label\n"}
	for _, s := range yes {
		if !HasOrigin(s) {
			t.Errorf("%q: no origin found", s)
		}
	}
	for _, s := range no {
		if HasOrigin(s) {
			t.Errorf("%q: origin found", s)
		}
	}
}

func TestOpcodeExampleStartsWithOrigin(t *testing.T) {
	e := load(opSrc).index["inc"]
	for _, d := range []string{ACME, Tass, Kick, DASM, CA65} {
		ex := opcodeExample(e, d)
		if !strings.HasPrefix(ex, OriginLines(d)) {
			t.Errorf("%s: %q", d, ex)
		}
		if d != CA65 && !HasOrigin(ex) {
			t.Errorf("%s: no origin in %q", d, ex)
		}
		if got := StripOrigin(ex); HasOrigin(got) {
			t.Errorf("%s: origin left in %q", d, got)
		}
	}
	// the INC example of the issue: code, rts, then the data
	ex := opcodeExample(e, ACME)
	want := "* = $c000\n        inc lo\n        bne skip\n        inc hi\nskip lda lo\n        sta $d020\n        rts\nlo !byte 0\nhi !byte 0\n"
	if ex != want {
		t.Errorf("INC example %q, want %q", ex, want)
	}
}

func TestEveryExampleKeepsItsOwnOrigin(t *testing.T) {
	for _, e := range load(opSrc).entries {
		if ex := opcodeExample(e, ACME); strings.Count(strings.ToLower(ex), "* =") > 1 {
			t.Errorf("%s: two origins", e.keys[0])
		}
	}
}
