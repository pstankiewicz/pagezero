package buffer

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// markers is a small marker layer: names on 0-based lines that follow edits
// the way bookmarks do, and stash the ones an edit drops.
type markers struct {
	b     *Buffer
	at    map[int]string
	moves int
}

type markStash struct {
	m   *markers
	got map[int]string
}

func (s *markStash) Restore() {
	for l, n := range s.got {
		if _, ok := s.m.at[l]; !ok {
			s.m.at[l] = n
		}
	}
}

func (s *markStash) Size() int { return 16 * len(s.got) }

func newMarkers(b *Buffer) *markers {
	m := &markers{b: b, at: map[int]string{}}
	b.AddOnEdit(m.shift)
	return m
}

func (m *markers) shift(e Edit) {
	if e.Moved {
		m.moves++
	}
	out := map[int]string{}
	dropped := map[int]string{}
	for l, n := range m.at {
		to, kept := shiftLine(l, e)
		if !kept {
			dropped[l] = n
			continue
		}
		out[to] = n
	}
	m.at = out
	if len(dropped) > 0 {
		m.b.Stash(&markStash{m: m, got: dropped})
	}
}

// shiftLine is the rule of ide.ShiftedLine, 0-based.
func shiftLine(l int, e Edit) (int, bool) {
	switch {
	case e.Moved:
		return e.MovedLine(l), true
	case e.WholeLines:
		switch {
		case l < e.Line, l == e.Line && e.Inserted > 0:
			return l, true
		case l < e.Line+e.Removed:
			return 0, false
		}
		return l + e.Inserted - e.Removed, true
	case e.LineStart && e.Removed == 0:
		if l >= e.Line {
			return l + e.Inserted, true
		}
		return l, true
	case l <= e.Line:
		return l, true
	case l <= e.Line+e.Removed:
		return 0, false
	}
	return l + e.Inserted - e.Removed, true
}

func (m *markers) String() string {
	var ls []int
	for l := range m.at {
		ls = append(ls, l)
	}
	sort.Ints(ls)
	var sb strings.Builder
	for _, l := range ls {
		fmt.Fprintf(&sb, "%d:%s ", l, m.at[l])
	}
	return strings.TrimSpace(sb.String())
}

func check(t *testing.T, b *Buffer, m *markers, text, marks string) {
	t.Helper()
	if got := string(b.Bytes()); got != text {
		t.Fatalf("text %q, want %q", got, text)
	}
	if got := m.String(); got != marks {
		t.Fatalf("markers %q, want %q", got, marks)
	}
}

func delLines(t *testing.T, b *Buffer, l1, l2 int) {
	t.Helper()
	if _, err := b.Edit(b.LineStart(l1), b.LineStart(l2+1), nil, Other); err != nil {
		t.Fatal(err)
	}
}

func TestUndoRestoresStashedMarkers(t *testing.T) {
	b := New([]byte("a\nb\nc\nd\n"))
	m := newMarkers(b)
	m.at[1], m.at[2], m.at[3] = "B", "C", "D"
	delLines(t, b, 1, 2) // dd of b and c
	check(t, b, m, "a\nd\n", "1:D")
	b.Undo()
	check(t, b, m, "a\nb\nc\nd\n", "1:B 2:C 3:D")
	b.Redo()
	check(t, b, m, "a\nd\n", "1:D")
	b.Undo()
	check(t, b, m, "a\nb\nc\nd\n", "1:B 2:C 3:D")
}

func TestUndoOfAnInsertStashesForRedo(t *testing.T) {
	b := New([]byte("a\nd\n"))
	m := newMarkers(b)
	b.Edit(2, 2, []byte("b\nc\n"), Other) // paste two lines
	m.at[1], m.at[2] = "B", "C"           // marked after the paste
	b.Undo()
	check(t, b, m, "a\nd\n", "")
	b.Redo()
	check(t, b, m, "a\nb\nc\nd\n", "1:B 2:C")
}

func TestBatchRestoresEachChangesMarkers(t *testing.T) {
	b := New([]byte("x\na\nb\nc\nx\nd\n"))
	m := newMarkers(b)
	m.at[1], m.at[2], m.at[3], m.at[5] = "A", "B", "C", "D"
	// Two places in one step, the later one first: join a+b, delete c+x.
	b.BatchSel(Other, nil, func() []Sel {
		b.Edit(b.LineStart(3), b.LineStart(5), nil, Other)
		b.Edit(b.LineEnd(1), b.LineEnd(1)+1, nil, Other)
		return nil
	})
	check(t, b, m, "x\nab\nd\n", "1:A 2:D")
	b.Undo()
	check(t, b, m, "x\na\nb\nc\nx\nd\n", "1:A 2:B 3:C 5:D")
	b.Redo()
	check(t, b, m, "x\nab\nd\n", "1:A 2:D")
}

func TestDeletesThatDropMarkersDoNotMerge(t *testing.T) {
	b := New([]byte("a\nb\nc\nd"))
	m := newMarkers(b)
	m.at[1], m.at[2] = "B", "C"
	// Delete at the end of line a, three times: joins b, then c.
	for i := 0; i < 2; i++ {
		at := b.LineEnd(0)
		b.Edit(at, at+1, nil, Deleting)
		b.Edit(at, at+1, nil, Deleting) // the first letter of the joined line
	}
	check(t, b, m, "a\nd", "")
	for b.UndoLen() > 0 {
		b.Undo()
	}
	check(t, b, m, "a\nb\nc\nd", "1:B 2:C")
}

func TestMoveLines(t *testing.T) {
	for _, tc := range []struct {
		name            string
		text            string
		first, last, to int
		want            string
	}{
		{"down", "a\nb\nc\nd\n", 1, 1, 2, "a\nc\nb\nd\n"},
		{"up", "a\nb\nc\nd\n", 2, 2, 1, "a\nc\nb\nd\n"},
		{"block down", "a\nb\nc\nd\ne\n", 0, 1, 3, "c\nd\ne\na\nb\n"},
		{"block up", "a\nb\nc\nd\ne", 3, 4, 0, "d\ne\na\nb\nc"},
		{"last line up", "a\nb\nc", 2, 2, 1, "a\nc\nb"},
		{"onto the last line", "a\nb\nc", 0, 0, 2, "b\nc\na"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := New([]byte(tc.text))
			m := newMarkers(b)
			n := tc.last - tc.first + 1
			for l := tc.first; l <= tc.last; l++ {
				m.at[l] = "m"
			}
			if err := b.MoveLines(tc.first, tc.last, tc.to); err != nil {
				t.Fatal(err)
			}
			var want []string
			for l := tc.to; l < tc.to+n; l++ {
				want = append(want, fmt.Sprintf("%d:m", l))
			}
			check(t, b, m, tc.want, strings.Join(want, " "))
			if m.moves != 1 || b.UndoLen() != 1 {
				t.Fatalf("%d move edits, %d steps", m.moves, b.UndoLen())
			}
			b.Undo()
			want = want[:0]
			for l := tc.first; l <= tc.last; l++ {
				want = append(want, fmt.Sprintf("%d:m", l))
			}
			check(t, b, m, tc.text, strings.Join(want, " "))
			b.Redo()
			if got := string(b.Bytes()); got != tc.want {
				t.Fatalf("redo %q", got)
			}
		})
	}
}

func TestMoveLinesRefusesBadRanges(t *testing.T) {
	b := New([]byte("a\nb\nc"))
	for _, r := range [][3]int{{-1, 0, 1}, {1, 0, 0}, {0, 3, 0}, {0, 0, 3}, {1, 2, 2}, {0, 0, -1}} {
		if err := b.MoveLines(r[0], r[1], r[2]); err != ErrRange {
			t.Errorf("MoveLines%v = %v", r, err)
		}
	}
	if err := b.MoveLines(1, 1, 1); err != nil || b.UndoLen() != 0 {
		t.Fatalf("a move to the same place: %v, %d steps", err, b.UndoLen())
	}
	b.SetReadOnly(true)
	if err := b.MoveLines(0, 0, 1); err != ErrReadOnly {
		t.Fatal(err)
	}
}

func TestMovedLineAndRange(t *testing.T) {
	e := Edit{Moved: true, MoveFrom: 2, MoveN: 2, MoveTo: 5} // lines 2-3 below 4-6
	got := make([]int, 9)
	for l := range got {
		got[l] = e.MovedLine(l)
	}
	if want := []int{0, 1, 5, 6, 2, 3, 4, 7, 8}; !reflect.DeepEqual(got, want) {
		t.Fatalf("MovedLine %v, want %v", got, want)
	}
	for _, tc := range []struct {
		first, last, a, b int
		ok                bool
	}{
		{0, 1, 0, 1, true},  // above
		{2, 3, 5, 6, true},  // the moved lines
		{4, 6, 2, 4, true},  // the lines they went past
		{1, 8, 1, 8, true},  // around all of it
		{0, 6, 0, 6, true},  // ends on the last rewritten line
		{3, 4, 3, 4, false}, // half moved
		{1, 3, 1, 3, false}, // one side only
	} {
		a, b, ok := e.MovedRange(tc.first, tc.last)
		if ok != tc.ok || ok && (a != tc.a || b != tc.b) {
			t.Errorf("MovedRange(%d, %d) = %d, %d, %v", tc.first, tc.last, a, b, ok)
		}
	}
}

func TestStashesAreBoundedByTheUndoCap(t *testing.T) {
	old := maxUndoBytes
	maxUndoBytes = 64 << 10
	defer func() { maxUndoBytes = old }()
	b := New([]byte(strings.Repeat("line\n", 200)))
	m := newMarkers(b)
	for i := 0; i < 5000; i++ {
		m.at[1] = strings.Repeat("n", 100)
		delLines(t, b, 1, 1)
		b.Edit(0, 0, []byte("line\n"), Other)
	}
	if b.undoBytes > maxUndoBytes {
		t.Fatalf("history holds %d bytes", b.undoBytes)
	}
	n := 0
	for _, g := range b.undo {
		for _, c := range g.changes {
			n += len(c.undone) + len(c.redone)
		}
	}
	if n == 0 || n > 2000 {
		t.Fatalf("%d stashes kept", n)
	}
	// A new edit forgets the redo steps and their stashes.
	b.Undo()
	b.Undo()
	if b.RedoLen() != 2 {
		t.Fatal(b.RedoLen())
	}
	b.Edit(0, 0, []byte("x"), Other)
	for _, g := range b.redo[:cap(b.redo)] {
		if g.changes != nil {
			t.Fatal("a dropped redo step still holds its changes")
		}
	}
	b.ClearHistory()
	if b.undoBytes != 0 || len(b.undo) != 0 {
		t.Fatal("history not cleared")
	}
}

func TestStashOutsideAListenerIsIgnored(t *testing.T) {
	b := New([]byte("a\nb\n"))
	b.Stash(&markStash{})
	if len(b.stashes) != 0 {
		t.Fatal("stash kept outside an edit")
	}
}
