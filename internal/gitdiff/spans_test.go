package gitdiff

import (
	"bytes"
	"strings"
	"testing"
)

func TestSpansAreOnePerChangedRun(t *testing.T) {
	old := []byte("a\nb\nc\nd\ne\nf\n")
	cur := []byte("a\nB\nc\nd\ne\nF\nG\n")
	sp, ok := Spans(old, cur)
	if !ok || len(sp) != 2 {
		t.Fatalf("spans %+v %v", sp, ok)
	}
	if sp[0].Start != 2 || sp[0].End != 4 || string(sp[0].Text) != "B\n" {
		t.Fatalf("first span %+v", sp[0])
	}
	if sp[1].Start != 10 || sp[1].End != 12 || string(sp[1].Text) != "F\nG\n" {
		t.Fatalf("second span %+v", sp[1])
	}
}

func TestSpansRebuildTheText(t *testing.T) {
	texts := []string{"", "a", "a\n", "a\nb", "a\nb\n", "b", "\n", "\n\n", "a\nx\nb", "x\na\nb\n", "a\nb\nx", "a\n\nb\n"}
	for _, o := range texts {
		for _, c := range texts {
			sp, ok := Spans([]byte(o), []byte(c))
			if !ok {
				continue // the caller falls back; correctness only matters when ok
			}
			if got := apply([]byte(o), sp); !bytes.Equal(got, []byte(c)) {
				t.Errorf("%q -> %q: got %q with %+v", o, c, got, sp)
			}
			for i := 1; i < len(sp); i++ {
				if sp[i].Start < sp[i-1].End {
					t.Errorf("%q -> %q: overlapping %+v", o, c, sp)
				}
			}
		}
	}
	// The usual cases are compared, not given up on.
	for _, tc := range [][2]string{{"a\nb", "a\nb\n"}, {"a\nb\n", "a\nb"}, {"a\nb", "a\nb\nc"}, {"a\nb\nc", "a\nb"}} {
		if _, ok := Spans([]byte(tc[0]), []byte(tc[1])); !ok {
			t.Errorf("%q -> %q gave up", tc[0], tc[1])
		}
	}
}

func TestSpansGiveUpOverTheLimits(t *testing.T) {
	big := []byte(strings.Repeat("x\n", MaxSpanBytes/2+1))
	if _, ok := Spans(big, []byte("y\n")); ok {
		t.Fatal("compared a text over the cap")
	}
	if _, ok := Spans([]byte("a\r\nb"), []byte("a\nc")); ok {
		t.Fatal("compared a text with CR")
	}
	// Many scattered changes reach the edit limit.
	var o, c strings.Builder
	for i := 0; i < 3*MaxEdits; i++ {
		o.WriteString("same\nold\n")
		c.WriteString("same\nnew\n")
	}
	if _, ok := Spans([]byte(o.String()), []byte(c.String())); ok {
		t.Fatal("passed the edit limit")
	}
}

func TestSpansRandomTexts(t *testing.T) {
	seed := uint32(1)
	next := func() uint32 { seed = seed*1664525 + 1013904223; return seed >> 16 }
	gen := func() []byte {
		n := int(next() % 12)
		out := make([]byte, n)
		for i := range out {
			out[i] = "ab\n"[next()%3]
		}
		return out
	}
	gaveUp := 0
	for i := 0; i < 20000; i++ {
		o, c := gen(), gen()
		sp, ok := Spans(o, c)
		if !ok {
			gaveUp++
			continue
		}
		if got := apply(o, sp); !bytes.Equal(got, c) {
			t.Fatalf("%q -> %q: got %q with %+v", o, c, got, sp)
		}
	}
	if gaveUp > 0 {
		t.Logf("%d of 20000 gave up", gaveUp)
	}
}
