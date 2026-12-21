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
