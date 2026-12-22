package basic

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Many unresolved targets must not make Assist quadratic (audit 53, A53-P1).
func TestAssistManyDeadTargetsLinear(t *testing.T) {
	var b strings.Builder
	for i := 1; b.Len() < 400000; i++ {
		fmt.Fprintf(&b, "%d on x goto 60001,60002,60003\n", i)
	}
	start := time.Now()
	Assist([]byte(b.String()), nil)
	if d := time.Since(start); d > speedFactor*3*time.Second {
		t.Fatalf("Assist took %v", d)
	}
}

func TestNearestNum(t *testing.T) {
	src := "10 print 1\n20 print 2\n40 goto 31\n50 goto 25\n"
	p := parseProgram([]byte(src), ResolveDialect([]byte(src), nil))
	for n, want := range map[int]int{0: 10, 14: 10, 15: 10, 16: 20, 30: 20, 31: 40, 33: 40, 100: 50} {
		if got := p.nearestNum(n); got != want {
			t.Errorf("nearestNum(%d) = %d, want %d", n, got, want)
		}
	}
}
