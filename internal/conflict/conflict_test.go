package conflict

import (
	"strings"
	"testing"
)

const two = "a\n<<<<<<< HEAD\nours1\nours2\n=======\ntheirs\n>>>>>>> feature\nb\n<<<<<<< HEAD\nx\n||||||| base\nold\n=======\ny\n>>>>>>> f\nc\n"

func TestScan(t *testing.T) {
	got := Scan([]byte(two))
	want := []Block{{1, -1, 4, 6}, {8, 10, 12, 14}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestScanIgnoresStrayAndOpen(t *testing.T) {
	for _, src := range []string{
		"", "=======\n", ">>>>>>> x\n", "<<<<<<< a\nx\n", "<<<<<<< a\nx\n=======\ny\n",
		"<<<<<<<x\n=======\n>>>>>>> a\n", "======== \n", "a ======= b\n",
	} {
		if got := Scan([]byte(src)); len(got) != 0 {
			t.Errorf("%q: %+v", src, got)
		}
	}
}

func TestScanCRLFAndNoFinalNewline(t *testing.T) {
	src := "<<<<<<< a\r\nx\r\n=======\r\ny\r\n>>>>>>> b"
	got := Scan([]byte(src))
	if len(got) != 1 || got[0] != (Block{0, -1, 2, 4}) {
		t.Fatalf("%+v", got)
	}
	out, ok := Resolve([]byte(src), got[0], Incoming)
	if !ok || string(out) != "y\r\n" {
		t.Fatalf("%q %v", out, ok)
	}
}

func TestResolve(t *testing.T) {
	src := []byte(two)
	blocks := Scan(src)
	cases := []struct {
		c    Choice
		want string
	}{
		{Current, "a\nours1\nours2\nb\n<<<<<<< HEAD\nx\n||||||| base\nold\n=======\ny\n>>>>>>> f\nc\n"},
		{Incoming, "a\ntheirs\nb\n<<<<<<< HEAD\nx\n||||||| base\nold\n=======\ny\n>>>>>>> f\nc\n"},
		{Both, "a\nours1\nours2\ntheirs\nb\n<<<<<<< HEAD\nx\n||||||| base\nold\n=======\ny\n>>>>>>> f\nc\n"},
	}
	for _, c := range cases {
		got, ok := Resolve(src, blocks[0], c.c)
		if !ok || string(got) != c.want {
			t.Errorf("choice %d: %q", c.c, got)
		}
	}
	got, _ := Resolve(src, blocks[1], Both)
	if !strings.HasSuffix(string(got), "b\nx\ny\nc\n") {
		t.Errorf("diff3 block: %q", got)
	}
	if _, ok := Resolve(src, Block{Start: 50, Mid: 51, End: 52, Base: -1}, Current); ok {
		t.Error("block outside the text resolved")
	}
}

func TestScanLinear(t *testing.T) {
	var b strings.Builder
	for range 50000 {
		b.WriteString("<<<<<<< a\n<<<<<<< a\n=======\n")
	}
	if got := Scan([]byte(b.String())); len(got) != 0 {
		t.Fatalf("%d blocks", len(got))
	}
}
