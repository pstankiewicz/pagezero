package ui

import (
	"path/filepath"
	"strconv"
	"testing"

	"pagezero/internal/problems"
)

func TestCharCol(t *testing.T) {
	line := []byte("zażółć = 1")
	// z a ż ó ł ć take 1, 1, 2, 2, 2, 2 bytes.
	for _, c := range []struct{ col, want int }{{0, 0}, {1, 1}, {2, 2}, {3, 3}, {5, 4}, {7, 5}, {9, 6}, {11, 7}} {
		if got := charCol(line, c.col); got != c.want {
			t.Errorf("col %d: %d, want %d", c.col, got, c.want)
		}
	}
	// A column past the line keeps the bytes that are left.
	if got := charCol([]byte("ąb"), 10); got != 9 {
		t.Errorf("past the end: %d", got)
	}
}

func TestProblemColumnIsInCharacters(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "* = $0810\n        rts\n",
		"b.asm":         "; zażółć gęślą\n        nop\n",
	})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	s := h.s
	// "zażółć" is 6 characters, 10 bytes; the problem is at the "g".
	line := "; zażółć gęślą"
	byteCol := len("; zażółć ") + 1
	charColWant := len([]rune("; zażółć ")) + 1
	p := problems.Problem{File: "b.asm", Line: 1, Col: byteCol, Message: "m"}
	// Not open: read from disk.
	if got := s.displayProblem(p).Col; got != charColWant {
		t.Errorf("disk: %d, want %d (line %q)", got, charColWant, line)
	}
	if byteCol == charColWant {
		t.Fatal("test line has no multi-byte letters")
	}
	// Open: read from the buffer, which can differ from the disk.
	od, err := s.openFile(filepath.Join(root, "b.asm"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.displayProblem(p).Col; got != charColWant {
		t.Errorf("open: %d, want %d", got, charColWant)
	}
	_ = od
	// The row text shows the character column; the problem itself keeps bytes.
	if row := rowText(s.displayProblem(p), nil, nil); row != "b.asm:1:"+strconv.Itoa(charColWant)+"  m" {
		t.Errorf("row %q", row)
	}
	if p.Col != byteCol {
		t.Error("the byte column of the problem was changed")
	}
	// An unreadable file keeps the byte column.
	q := problems.Problem{File: "nope.asm", Line: 1, Col: 5}
	if got := s.displayProblem(q).Col; got != 5 {
		t.Errorf("missing file: %d", got)
	}
}
