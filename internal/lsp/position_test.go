package lsp

import (
	"math/rand"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// applyChange applies one change to a text, the way a server does.
func applyChange(text string, c Change) string {
	x := NewLineIndex(text)
	return text[:x.Offset(c.Range.Start)] + c.Text + text[x.Offset(c.Range.End):]
}

func TestPositionMultibyte(t *testing.T) {
	// é is 2 bytes and 1 unit; 😀 is 4 bytes and 2 units; 漢 is 3 bytes and 1 unit.
	text := "aé😀漢b\nzz"
	x := NewLineIndex(text)
	cases := []struct {
		off  int
		want Position
	}{
		{0, Position{0, 0}},
		{1, Position{0, 1}},
		{2, Position{0, 1}}, // inside é: start of é
		{3, Position{0, 2}},
		{5, Position{0, 2}}, // inside 😀
		{7, Position{0, 4}},
		{10, Position{0, 5}},
		{11, Position{0, 6}}, // end of line 0 content (before \n)
		{12, Position{1, 0}},
		{14, Position{1, 2}},
		{99, Position{1, 2}},
		{-5, Position{0, 0}},
	}
	for _, c := range cases {
		if got := x.Position(c.off); got != c.want {
			t.Errorf("Position(%d) = %+v, want %+v", c.off, got, c.want)
		}
	}
	offs := []struct {
		p    Position
		want int
	}{
		{Position{0, 3}, 3},   // in the middle of the surrogate pair: its start
		{Position{0, 4}, 7},   // after 😀
		{Position{0, 99}, 11}, // past the end of the line: end of content
		{Position{1, 1}, 13},
		{Position{5, 0}, len(text)},
		{Position{-1, 0}, 0},
		{Position{0, -3}, 0},
	}
	for _, c := range offs {
		if got := x.Offset(c.p); got != c.want {
			t.Errorf("Offset(%+v) = %d, want %d", c.p, got, c.want)
		}
	}
}

func TestPositionLineBreaks(t *testing.T) {
	text := "ab\r\ncd\ref\ngh\r"
	x := NewLineIndex(text)
	if x.Lines() != 5 {
		t.Fatalf("lines = %d", x.Lines())
	}
	cases := []struct {
		off  int
		want Position
	}{
		{2, Position{0, 2}},
		{3, Position{0, 2}}, // between \r and \n: still the end of line 0
		{4, Position{1, 0}},
		{6, Position{1, 2}},
		{7, Position{2, 0}}, // after a lone \r
		{9, Position{2, 2}},
		{10, Position{3, 0}},
		{12, Position{3, 2}},
		{13, Position{4, 0}},
	}
	for _, c := range cases {
		if got := x.Position(c.off); got != c.want {
			t.Errorf("Position(%d) = %+v, want %+v", c.off, got, c.want)
		}
	}
	if got := x.Offset(Position{0, 50}); got != 2 {
		t.Errorf("end of line 0 = %d, want 2 (before the CRLF)", got)
	}
	if got := x.Offset(Position{3, 50}); got != 12 {
		t.Errorf("end of line 3 = %d, want 12", got)
	}
}

func TestPositionRoundTrip(t *testing.T) {
	texts := []string{"", "x", "a\r\nb", "é😀\n漢\r\n\r\nend", "tab\there\r"}
	for _, text := range texts {
		x := NewLineIndex(text)
		for off := 0; off <= len(text); off++ {
			p := x.Position(off)
			back := x.Offset(p)
			// An offset inside a rune or a line break maps to the start of
			// it; mapping that again must be stable.
			if back > off || x.Position(back) != p {
				t.Errorf("%q: off %d -> %+v -> %d", text, off, p, back)
			}
			if utf8.ValidString(text) && off < len(text) && utf8.RuneStart(text[off]) && text[off] != '\n' && !(text[off] == '\n' && off > 0 && text[off-1] == '\r') && back != off {
				t.Errorf("%q: off %d at a rune start came back as %d", text, off, back)
			}
		}
	}
}

func TestInvalidUTF8CountsOneUnit(t *testing.T) {
	text := "a\xffb"
	x := NewLineIndex(text)
	if got := x.Position(3); got != (Position{0, 3}) {
		t.Fatalf("got %+v", got)
	}
}

func TestDiffAndApply(t *testing.T) {
	cases := [][2]string{
		{"", "abc"},
		{"abc", ""},
		{"abc", "abc"},
		{"hello world", "hello brave new world"},
		{"é😀x", "é😁x"}, // 😀 and 😁 share the first 3 bytes
		{"aé", "aè"},   // é and è share the first byte
		{"line1\r\nline2", "line1\r\nlineX\r\nline2"},
		{"a\r\nb", "a\nb"},
		{"a\nb", "a\r\nb"},
		{"x\r\n", "x\r"},
		{"x\r", "x\r\n"},
		{"漢字漢字", "漢字字"},
		{"aaa", "aaaa"},
		{"abab", "ab"},
	}
	for _, c := range cases {
		x := NewLineIndex(c[0])
		ch, ok := Diff(x, c[0], c[1])
		if ok != (c[0] != c[1]) {
			t.Errorf("%q -> %q: ok = %v", c[0], c[1], ok)
			continue
		}
		if !ok {
			continue
		}
		if got := applyChange(c[0], ch); got != c[1] {
			t.Errorf("%q -> %q: applying %+v gave %q", c[0], c[1], ch, got)
		}
		// The change must not cut a rune or a CRLF pair.
		for _, p := range []Position{ch.Range.Start, ch.Range.End} {
			off := x.Offset(p)
			if off < len(c[0]) && !utf8.RuneStart(c[0][off]) {
				t.Errorf("%q -> %q: change starts inside a rune", c[0], c[1])
			}
			if off > 0 && off < len(c[0]) && c[0][off-1] == '\r' && c[0][off] == '\n' {
				t.Errorf("%q -> %q: change splits a CRLF", c[0], c[1])
			}
		}
	}
}

func TestDiffRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	alphabet := []string{"a", "b", "é", "😀", "漢", "\n", "\r\n", "\r", " ", "x"}
	gen := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		return b.String()
	}
	for i := range 3000 {
		old := gen(rng.Intn(20))
		var next string
		if rng.Intn(3) == 0 {
			next = gen(rng.Intn(20))
		} else { // a local edit, the usual case
			o := []rune(old)
			a := rng.Intn(len(o) + 1)
			b := a + rng.Intn(len(o)-a+1)
			next = string(o[:a]) + gen(rng.Intn(4)) + string(o[b:])
		}
		ch, ok := Diff(NewLineIndex(old), old, next)
		if !ok {
			if old != next {
				t.Fatalf("%d: no change for %q -> %q", i, old, next)
			}
			continue
		}
		if got := applyChange(old, ch); got != next {
			t.Fatalf("%d: %q -> %q: %+v gave %q", i, old, next, ch, got)
		}
	}
}

// Building the index and converting must be linear: a 6 MB text with a
// million lines is handled in a fraction of a second.
func TestLinearOnBigText(t *testing.T) {
	line := "int é = 😀; // 漢字\r\n"
	text := strings.Repeat(line, 300000)
	start := time.Now()
	x := NewLineIndex(text)
	var sum int
	for l := 0; l < x.Lines(); l += 1000 {
		p := Position{Line: l, Character: 7}
		sum += x.Offset(p)
		sum += x.Position(x.Offset(p)).Character
	}
	if sum == 0 {
		t.Fatal("no work done")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	// One very long line: converting inside it scans only that line once.
	long := strings.Repeat("é", 2_000_000)
	y := NewLineIndex(long)
	if got := y.Offset(Position{0, 1_000_000}); got != 2_000_000 {
		t.Fatalf("offset in a long line = %d", got)
	}
}

func TestLineIndexReplaceMatchesRebuild(t *testing.T) {
	pieces := []string{"", "a", "\n", "\r", "\r\n", "bc\n", "\n\r", "x\r", "\u00e9\n", "😀"}
	rnd := uint32(1)
	next := func(n int) int { rnd = rnd*1664525 + 1013904223; return int(rnd>>8) % n }
	for iter := 0; iter < 300; iter++ {
		var text string
		for i := 0; i < next(12); i++ {
			text += pieces[next(len(pieces))]
		}
		x := NewLineIndex(text)
		for step := 0; step < 8; step++ {
			a := next(len(text) + 1)
			b := a + next(len(text)-a+1)
			repl := pieces[next(len(pieces))] + pieces[next(len(pieces))]
			x = x.Replace(a, b, repl)
			text = text[:a] + repl + text[b:]
			want := NewLineIndex(text)
			if x.Text() != text || len(x.starts) != len(want.starts) {
				t.Fatalf("text %q: starts %v, want %v", text, x.starts, want.starts)
			}
			for i := range x.starts {
				if x.starts[i] != want.starts[i] {
					t.Fatalf("text %q: starts %v, want %v", text, x.starts, want.starts)
				}
			}
		}
	}
}
