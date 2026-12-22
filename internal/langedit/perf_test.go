package langedit

import (
	"strings"
	"testing"
	"time"
)

// The Pascal provider must answer fast on a big file of unclosed headers;
// it runs on the window goroutine (audit 53, A53-P1).
func TestPascalProviderBigFileFast(t *testing.T) {
	src := strings.Repeat("procedure p(\n", 390000/13) + "pro"
	b := buf(src)
	p := For("pascal", Env{Suffix: ".pas"})
	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, ok := p.Complete(b, len(src)); !ok {
			t.Fatal("no completion")
		}
	}
	if d := time.Since(start); d > speedFactor*2*time.Second {
		t.Fatalf("three completions took %v", d)
	}
}
