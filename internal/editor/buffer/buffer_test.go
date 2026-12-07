package buffer

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// model is the obvious implementation the piece table must agree with.
func checkModel(t *testing.T, b *Buffer, want []byte) {
	t.Helper()
	if got := b.Bytes(); !bytes.Equal(got, want) {
		t.Fatalf("text = %q, want %q", got, want)
	}
	if b.Len() != len(want) {
		t.Fatalf("Len = %d, want %d", b.Len(), len(want))
	}
	lines := bytes.Split(want, []byte("\n"))
	if b.Lines() != len(lines) {
		t.Fatalf("Lines = %d, want %d", b.Lines(), len(lines))
	}
	off := 0
	for i, l := range lines {
		if got := b.LineStart(i); got != off {
			t.Fatalf("LineStart(%d) = %d, want %d", i, got, off)
		}
		if got := b.LineEnd(i); got != off+len(l) {
			t.Fatalf("LineEnd(%d) = %d, want %d", i, got, off+len(l))
		}
		if got := b.Line(i, nil); !bytes.Equal(got, l) {
			t.Fatalf("Line(%d) = %q, want %q", i, got, l)
		}
		for c := 0; c <= len(l); c++ {
			if gl, gc := b.LineOf(off + c); gl != i || gc != c {
				t.Fatalf("LineOf(%d) = %d,%d, want %d,%d", off+c, gl, gc, i, c)
			}
		}
		off += len(l) + 1
	}
}

func TestRandomEditsAgainstModel(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	alphabet := []byte("ab\n\xff ")
	for round := 0; round < 200; round++ {
		init := randBytes(r, alphabet, r.IntN(40))
		b := New(append([]byte(nil), init...))
		model := append([]byte(nil), init...)
		var history [][]byte
		for step := 0; step < 30; step++ {
			start := r.IntN(len(model) + 1)
			end := start + r.IntN(len(model)-start+1)
			text := randBytes(r, alphabet, r.IntN(6))
			if start != end || len(text) > 0 { // a no-op edit is not recorded
				history = append(history, append([]byte(nil), model...))
			}
			if _, err := b.Edit(start, end, text, Other); err != nil {
				t.Fatal(err)
			}
			model = append(append(append([]byte(nil), model[:start]...), text...), model[end:]...)
			checkModel(t, b, model)
		}
		// Undo everything, then redo everything.
		for i := len(history) - 1; i >= 0; i-- {
			if _, ok := b.Undo(); !ok {
				t.Fatal("Undo failed")
			}
			checkModel(t, b, history[i])
		}
		if _, ok := b.Undo(); ok {
			t.Fatal("Undo past the start")
		}
		for i := 1; i < len(history); i++ {
			b.Redo()
			checkModel(t, b, history[i])
		}
		b.Redo()
		checkModel(t, b, model)
	}
}

func randBytes(r *rand.Rand, alphabet []byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = alphabet[r.IntN(len(alphabet))]
	}
	return out
}

func TestLineEndings(t *testing.T) {
	cases := []struct {
		in    string
		eol   EOL
		mixed bool
		text  string
	}{
		{"a\nb\n", LF, false, "a\nb\n"},
		{"a\r\nb\r\n", CRLF, false, "a\nb\n"},
		{"a\rb\r", CR, false, "a\nb\n"},
		{"a\r\nb\nc\r\n", CRLF, true, "a\nb\nc\n"},
		{"a\nb\r\n", LF, true, "a\nb\n"},
		{"no newline", LF, false, "no newline"},
		{"", LF, false, ""},
	}
	for _, c := range cases {
		b := New([]byte(c.in))
		if b.EOL() != c.eol || b.Mixed() != c.mixed || string(b.Bytes()) != c.text {
			t.Errorf("New(%q): eol %v mixed %v text %q", c.in, b.EOL(), b.Mixed(), b.Bytes())
		}
		var out bytes.Buffer
		if err := b.Encode(&out); err != nil {
			t.Fatal(err)
		}
		if !c.mixed && out.String() != c.in {
			t.Errorf("round trip of %q gave %q", c.in, out.String())
		}
	}
}

func TestSaveConvertsInsertedText(t *testing.T) {
	b := New([]byte("a\r\nb\r\n"))
	if _, err := b.Edit(2, 2, []byte("x\r\ny\n"), Other); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := b.Save(&out); err != nil {
		t.Fatal(err)
	}
	if want := "a\r\nx\r\ny\r\nb\r\n"; out.String() != want {
		t.Errorf("saved %q, want %q", out.String(), want)
	}
}

func TestInvalidUTF8RoundTrip(t *testing.T) {
	in := []byte("10 print \"\x93\xff\xc1\"\r\n20 goto 10\r\n")
	b := New(append([]byte(nil), in...))
	var out bytes.Buffer
	if err := b.Encode(&out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), in) {
		t.Errorf("round trip changed bytes: %q", out.Bytes())
	}
}

func TestEditRange(t *testing.T) {
	b := New([]byte("abc"))
	for _, r := range [][2]int{{-1, 0}, {2, 1}, {0, 4}} {
		if _, err := b.Edit(r[0], r[1], nil, Other); err != ErrRange {
			t.Errorf("Edit(%d,%d) err = %v", r[0], r[1], err)
		}
	}
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func TestUndoGroupsTyping(t *testing.T) {
	clk := &fakeClock{t: time.Unix(0, 0)}
	b := New(nil)
	b.now = clk.now
	at := 0
	for _, c := range "hello" {
		at, _ = b.Edit(at, at, []byte(string(c)), Typing)
		clk.t = clk.t.Add(100 * time.Millisecond)
	}
	// A pause starts a new step.
	clk.t = clk.t.Add(2 * time.Second)
	at, _ = b.Edit(at, at, []byte("!"), Typing)
	// A newline starts a new step too.
	at, _ = b.Edit(at, at, []byte("\n"), Typing)
	at, _ = b.Edit(at, at, []byte("x"), Typing)
	_ = at
	want := []string{"hello!\n", "hello!", "hello", ""}
	for _, w := range want {
		b.Undo()
		if got := string(b.Bytes()); got != w {
			t.Fatalf("after undo: %q, want %q", got, w)
		}
	}
}

func TestUndoGroupsBackspaceAndDelete(t *testing.T) {
	b := New([]byte("abcdef"))
	b.Edit(5, 6, nil, Deleting) // backspace at end
	b.Edit(4, 5, nil, Deleting)
	b.Edit(0, 1, nil, Deleting) // not adjacent: new step
	b.Edit(0, 1, nil, Deleting) // forward delete at the same place
	if got := string(b.Bytes()); got != "cd" {
		t.Fatalf("text %q", got)
	}
	if caret, _ := b.Undo(); string(b.Bytes()) != "abcd" || caret != 2 {
		t.Fatalf("undo 1: %q caret %d", b.Bytes(), caret)
	}
	if caret, _ := b.Undo(); string(b.Bytes()) != "abcdef" || caret != 6 {
		t.Fatalf("undo 2: %q caret %d", b.Bytes(), caret)
	}
}

func TestBatch(t *testing.T) {
	b := New([]byte("a\nb\nc"))
	b.Batch(func() {
		for _, line := range []int{2, 1, 0} {
			s := b.LineStart(line)
			b.Edit(s, s, []byte("  "), Other)
		}
	})
	if got := string(b.Bytes()); got != "  a\n  b\n  c" {
		t.Fatalf("text %q", got)
	}
	b.Undo()
	if got := string(b.Bytes()); got != "a\nb\nc" {
		t.Fatalf("after undo %q", got)
	}
}

func TestModified(t *testing.T) {
	b := New([]byte("x"))
	if b.Modified() {
		t.Fatal("new buffer modified")
	}
	b.Edit(1, 1, []byte("y"), Typing)
	if !b.Modified() {
		t.Fatal("edit not modified")
	}
	b.Save(&bytes.Buffer{})
	if b.Modified() {
		t.Fatal("modified after save")
	}
	b.Edit(2, 2, []byte("z"), Typing) // must not merge across the save
	b.Undo()
	if b.Modified() || string(b.Bytes()) != "xy" {
		t.Fatalf("undo to save point: modified %v text %q", b.Modified(), b.Bytes())
	}
	b.Undo()
	if !b.Modified() {
		t.Fatal("undo past save point not modified")
	}
	b.Redo()
	if b.Modified() {
		t.Fatal("redo to save point modified")
	}
}

func TestLargeFile(t *testing.T) {
	line := "        lda #$00   ; clear\n"
	data := []byte(strings.Repeat(line, 40000))
	b := New(data)
	if b.Lines() != 40001 {
		t.Fatalf("Lines = %d", b.Lines())
	}
	if got := b.LineStart(20000); got != 20000*len(line) {
		t.Fatalf("LineStart = %d", got)
	}
}

func BenchmarkNew1MB(b *testing.B) {
	data := []byte(strings.Repeat("        lda #$00   ; clear the border colour\r\n", 1<<20/46))
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		New(append([]byte(nil), data...))
	}
}

func BenchmarkTypingInLargeFile(b *testing.B) {
	data := []byte(strings.Repeat("        lda #$00   ; clear\n", 40000))
	buf := New(data)
	at := buf.LineStart(20000)
	for b.Loop() {
		at, _ = buf.Edit(at, at, []byte("x"), Typing)
		buf.LineStart(20000)
	}
}
