package zpasm

import (
	"strings"
	"testing"
	"time"
)

func TestUnarySignRunIsLinear(t *testing.T) {
	for _, sign := range []string{"-", "+"} {
		src := "!byte " + strings.Repeat(sign, 1000000) + "1\n"
		start := time.Now()
		r := one(t, ACME, src)
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("%q run took %v", sign, d)
		}
		if r.OK() || !strings.Contains(diagText(r), "nested too deep") {
			t.Fatalf("want depth error, got:\n%s", diagText(r))
		}
	}
	// a shallow run still works
	r := one(t, ACME, "* = $1000\n!byte ---1, +++2\n")
	mustOK(t, r)
	if b := r.Items[0].Bytes; len(b) != 2 || b[0] != 0xff || b[1] != 2 {
		t.Fatalf("bytes = %v", b)
	}
}

// The column is a byte offset in the line, as the editor expects.
func TestDiagnosticColumnCountsBytes(t *testing.T) {
	r := one(t, ACME, "* = $1000\n!text \"żółw\" : lda #$1234\n")
	if r.OK() {
		t.Fatal("want an error")
	}
	line := "!text \"żółw\" : lda #$1234"
	want := strings.Index(line, "#") + 1
	for _, d := range r.Diagnostics {
		if d.Col < want || d.Col > want+1 {
			t.Fatalf("col = %d, want about %d (bytes): %v", d.Col, want, d)
		}
	}
}

func TestOneMistakeOneError(t *testing.T) {
	r := one(t, ACME, "* = $1000\n!text \"abc\n")
	if n := len(r.Diagnostics); n != 1 || r.Diagnostics[0].Message != "unterminated string" {
		t.Fatalf("want one unterminated string error:\n%s", diagText(r))
	}
}

func TestNoSettleErrorAfterUndefinedSymbol(t *testing.T) {
	for _, src := range []string{"* = $1000\na = a+1\n", "* = $1000\na = b\nb = a\n"} {
		r := one(t, ACME, src)
		if r.OK() || strings.Contains(diagText(r), "did not settle") {
			t.Fatalf("%q:\n%s", src, diagText(r))
		}
	}
}

func TestStzOnNMOSNamesTheCPU(t *testing.T) {
	r := one(t, ACME, "* = $1000\n stz $10\n")
	if r.OK() || !strings.Contains(diagText(r), "needs the 65C02") || strings.Contains(diagText(r), "syntax error") {
		t.Fatalf("diagnostics:\n%s", diagText(r))
	}
}

func TestDiagnosticsSortedByPosition(t *testing.T) {
	r := one(t, ACME, "* = $1000\n lda #$1234\n sta undefined1\n lda #$5678\n")
	last := 0
	for _, d := range r.Diagnostics {
		if d.Line < last {
			t.Fatalf("not sorted:\n%s", diagText(r))
		}
		last = d.Line
	}
	if len(r.Diagnostics) < 2 {
		t.Fatalf("diagnostics:\n%s", diagText(r))
	}
}

func TestIndirectJmpPageBugWarning(t *testing.T) {
	r := one(t, ACME, "* = $1000\n jmp ($12ff)\n jmp ($12fe)\n")
	mustOK(t, r)
	w := 0
	for _, d := range r.Diagnostics {
		if d.Severity == SevWarning && strings.Contains(d.Message, "$12ff") {
			w++
		}
	}
	if len(r.Diagnostics) != 1 || w != 1 || r.Diagnostics[0].Line != 2 {
		t.Fatalf("diagnostics:\n%s", diagText(r))
	}
	r = one(t, ACME, "!cpu 65c02\n* = $1000\n jmp ($12ff)\n")
	mustOK(t, r)
	if len(r.Diagnostics) != 0 {
		t.Fatalf("65C02 must not warn:\n%s", diagText(r))
	}
}
