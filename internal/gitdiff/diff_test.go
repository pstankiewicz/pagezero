package gitdiff

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// marks renders Result.Cur: "." unchanged, "+" added, "~" modified, "^" a
// deletion above the line, "v" a deletion below it.
func marks(r *Result) string {
	var sb strings.Builder
	for _, m := range r.Cur {
		if m&DelAbove != 0 {
			sb.WriteByte('^')
		}
		switch {
		case m&Added != 0:
			sb.WriteByte('+')
		case m&Modified != 0:
			sb.WriteByte('~')
		default:
			sb.WriteByte('.')
		}
		if m&DelBelow != 0 {
			sb.WriteByte('v')
		}
	}
	return sb.String()
}

func TestDiffTable(t *testing.T) {
	tests := []struct {
		name, base, cur, want string
	}{
		{"same", "a\nb\nc\n", "a\nb\nc\n", "..."},
		{"empty both", "", "", "."},
		{"add at end", "a\nb\n", "a\nb\nc\n", "..+"},
		{"add at start", "b\nc\n", "a\nb\nc\n", "+.."},
		{"add middle", "a\nc\n", "a\nb\nc\n", ".+."},
		{"modify", "a\nb\nc\n", "a\nX\nc\n", ".~."},
		{"modify and grow", "a\nb\nc\n", "a\nX\nY\nc\n", ".~+."},
		{"delete middle", "a\nb\nc\n", "a\nc\n", ".^."},
		{"delete last", "a\nb\nc\n", "a\nb\n", "..v"},
		{"delete first", "a\nb\nc\n", "b\nc\n", "^.."},
		{"modify and shrink", "a\nb\nc\nd\n", "a\nX\nd\n", ".~v."},
		{"all new", "", "a\nb\n", "++"},
		{"all deleted", "a\nb\n", "", "^."},
		{"no final newline in base", "a\nb", "a\nb\n", ".."},
		{"no final newline in buffer", "a\nb\n", "a\nb", ".."},
		{"crlf base", "a\r\nb\r\nc\r\n", "a\nb\nc\n", "..."},
		{"crlf base with change", "a\r\nb\r\nc\r\n", "a\nX\nc\n", ".~."},
		{"crlf buffer lines", "a\nb\n", "a\r\nb\r\n", ".."},
	}
	for _, tt := range tests {
		if got := marks(Diff(tt.base, tt.cur)); got != tt.want {
			t.Errorf("%s: marks %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestDiffHunksAndBase(t *testing.T) {
	r := Diff("a\nb\nc\nd\ne\n", "a\nX\nc\nd\nY\nZ\n")
	if len(r.Hunks) != 2 {
		t.Fatalf("hunks %+v", r.Hunks)
	}
	if r.Hunks[0] != (Hunk{1, 1, 1, 1}) || r.Hunks[1] != (Hunk{4, 1, 4, 2}) {
		t.Errorf("hunks %+v", r.Hunks)
	}
	if r.BaseMark(1)&Modified == 0 || r.BaseMark(4)&Modified == 0 || r.BaseMark(0) != 0 {
		t.Errorf("base marks %v", r.Base)
	}
	r = Diff("a\nb\nc\n", "a\nc\n")
	if r.BaseMark(1)&Removed == 0 {
		t.Errorf("base marks %v", r.Base)
	}
	if r.CurMark(99) != 0 || (*Result)(nil).CurMark(0) != 0 || (*Result)(nil).BaseMark(0) != 0 || (*Result)(nil).Changed() {
		t.Error("out of range or nil")
	}
	if !r.Changed() || Diff("a\n", "a\n").Changed() {
		t.Error("Changed")
	}
}

// Whatever the texts, the lines outside the hunks are equal and in step.
func TestDiffConsistent(t *testing.T) {
	seed := uint32(7)
	rnd := func(n int) int { seed = seed*1664525 + 1013904223; return int(seed>>8) % n }
	for it := 0; it < 500; it++ {
		var a, b []string
		for i, n := 0, rnd(40); i < n; i++ {
			a = append(a, fmt.Sprint(rnd(6)))
		}
		for i, n := 0, rnd(40); i < n; i++ {
			b = append(b, fmt.Sprint(rnd(6)))
		}
		base, cur := strings.Join(a, "\n"), strings.Join(b, "\n")
		r := Diff(base, cur)
		i, j := 0, 0
		for _, h := range r.Hunks {
			if h.BaseStart-i != h.CurStart-j {
				t.Fatalf("it %d: out of step before %+v\n%q\n%q", it, h, base, cur)
			}
			for ; i < h.BaseStart; i, j = i+1, j+1 {
				if a[i] != b[j] {
					t.Fatalf("it %d: lines %d/%d differ outside hunks %+v\n%q\n%q", it, i, j, r.Hunks, base, cur)
				}
			}
			i, j = h.BaseStart+h.BaseLen, h.CurStart+h.CurLen
		}
		if len(a)-i != len(b)-j {
			t.Fatalf("it %d: tails differ in length", it)
		}
		for ; i < len(a); i, j = i+1, j+1 {
			if a[i] != b[j] {
				t.Fatalf("it %d: tail differs %d/%d", it, i, j)
			}
		}
	}
}

func TestDiffMinimal(t *testing.T) {
	// One inserted line in a long text is one hunk of one line.
	var a []string
	for i := 0; i < 5000; i++ {
		a = append(a, fmt.Sprint("line ", i))
	}
	b := append(append(append([]string{}, a[:2500]...), "new"), a[2500:]...)
	r := Diff(strings.Join(a, "\n"), strings.Join(b, "\n"))
	if len(r.Hunks) != 1 || r.Hunks[0] != (Hunk{2500, 0, 2500, 1}) || r.Capped {
		t.Errorf("%+v capped=%v", r.Hunks, r.Capped)
	}
}

func TestDiffCapped(t *testing.T) {
	// Two texts with no common lines and a huge distance: the cap applies and
	// the answer is one block, quickly.
	var a, b []string
	for i := 0; i < 20000; i++ {
		a = append(a, fmt.Sprint("a", i))
		b = append(b, fmt.Sprint("b", i))
	}
	start := time.Now()
	r := Diff(strings.Join(a, "\n"), strings.Join(b, "\n"))
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("took %v", d)
	}
	if !r.Capped || len(r.Hunks) != 1 || r.Hunks[0].BaseLen != 20000 || r.Hunks[0].CurLen != 20000 {
		t.Errorf("capped=%v hunks=%+v", r.Capped, r.Hunks)
	}
	if r.CurMark(0)&Modified == 0 || r.CurMark(19999)&Modified == 0 {
		t.Error("marks missing")
	}
}

func TestDiffPathologicalStaysFast(t *testing.T) {
	start := time.Now()
	// Mostly equal lines with a difference at the end.
	rep := strings.Repeat("x\n", 200000)
	if r := Diff(rep, rep+"y\n"); len(r.Hunks) != 1 {
		t.Errorf("%+v", r.Hunks)
	}
	// Alternating lines against the shifted pattern.
	Diff(strings.Repeat("x\ny\n", 100000), strings.Repeat("y\nx\n", 100000))
	// Completely different one-character lines, many of them.
	Diff(strings.Repeat("a\n", 300000), strings.Repeat("b\n", 300000))
	// A million empty lines against a hundred thousand.
	Diff(strings.Repeat("\n", 1000000), strings.Repeat("\n", 100000)+"z\n")
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestDiffTooBig(t *testing.T) {
	if Diff("", strings.Repeat("a", MaxBytes+1)) != nil {
		t.Error("over MaxBytes")
	}
	if Diff(strings.Repeat("\n", MaxLines+1), "") != nil {
		t.Error("over MaxLines")
	}
}
