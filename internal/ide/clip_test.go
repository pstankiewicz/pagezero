package ide

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// clip cuts a long message on a character boundary and marks the cut
// (audit 47, A47-P2).
func TestClipCutsOnARuneBoundary(t *testing.T) {
	if got := clip("short ą"); got != "short ą" {
		t.Fatalf("%q", got)
	}
	exact := strings.Repeat("a", maxLogLength)
	if got := clip(exact); got != exact {
		t.Fatal("a message of the limit was cut")
	}
	for pad := maxLogLength - 6; pad <= maxLogLength; pad++ {
		in := strings.Repeat("a", pad) + "ąęść" + strings.Repeat("ż", 50)
		got := clip(in)
		if !utf8.ValidString(got) || len(got) > maxLogLength || !strings.HasSuffix(got, "…") {
			t.Fatalf("pad %d: %q (%d bytes)", pad, got, len(got))
		}
		if !strings.HasPrefix(in, strings.TrimSuffix(got, "…")) {
			t.Fatalf("pad %d: not a prefix", pad)
		}
	}
}
