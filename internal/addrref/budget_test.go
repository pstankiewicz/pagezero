package addrref

import (
	"strings"
	"testing"
	"time"
)

// TestChainsAreNotExponential: names that each use the next one many times
// are worked out once, not once for every path.
func TestChainsAreNotExponential(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 7; i++ {
		next := "n" + itoa(i+1)
		b.WriteString("n" + itoa(i) + " = " + strings.Repeat(next+"+", 30) + next + "\n")
	}
	b.WriteString("n7 = 1\n  lda |n0\n")
	start := time.Now()
	refs := resolve(t, LangAsm, b.String(), testEnv())
	if time.Since(start) > 500*time.Millisecond {
		t.Errorf("took %v", time.Since(start))
	}
	if len(refs) == 0 {
		t.Fatal("no reference")
	}
	// 31^7 is far over the address space: it is a range error, or unknown.
	if refs[0].Known {
		t.Errorf("%+v", refs[0])
	}
}

func TestBasicChainsAreBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString("1 A=1\n")
	for i := 0; i < 40; i++ {
		b.WriteString(itoa(i+2) + " " + string(rune('A'+(i+1)%26)) + string(rune('A'+(i+1)/26)) + "=" + string(rune('A'+i%26)) + string(rune('A'+i/26)) + "+" + string(rune('A'+i%26)) + string(rune('A'+i/26)) + "\n")
	}
	b.WriteString("100 POKE |AA,0\n")
	start := time.Now()
	resolve(t, LangBasic, b.String(), testEnv())
	if time.Since(start) > 500*time.Millisecond {
		t.Errorf("took %v", time.Since(start))
	}
}
