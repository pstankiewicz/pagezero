package vim

import (
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/search"
)

// testHost is a Host on a plain buffer, with no folds and a fixed view.
type testHost struct {
	buf      *buffer.Buffer
	sels     []buffer.Sel
	prim     int
	top      int
	rows     int
	clip     string
	cmds     []Command
	hl       *search.Matcher
	lang     string
	complete bool
	folds    []foldCall
	ranges   [][2]int
}

// foldCall is a call of Fold.
type foldCall struct {
	op   FoldOp
	line int
}

func newTestHost(text string) *testHost {
	return &testHost{buf: buffer.New([]byte(text)), sels: []buffer.Sel{{}}, rows: 20}
}

func (h *testHost) Buffer() *buffer.Buffer    { return h.buf }
func (h *testHost) Sels() ([]buffer.Sel, int) { return append([]buffer.Sel(nil), h.sels...), h.prim }
func (h *testHost) SetSels(s []buffer.Sel, p int) {
	h.sels, h.prim = append([]buffer.Sel(nil), s...), p
}
func (h *testHost) Edit(start, end int, text []byte) {
	_, _ = h.buf.Edit(start, end, text, buffer.Other)
}

func (h *testHost) Type(text string) {
	for i := len(h.sels) - 1; i >= 0; i-- {
		s := h.sels[i]
		lo, hi := min(s.Anchor, s.Head), max(s.Anchor, s.Head)
		at, _ := h.buf.Edit(lo, hi, []byte(text), buffer.Typing)
		h.shiftAfter(i, len(text)-(hi-lo))
		h.sels[i] = buffer.Sel{Anchor: at, Head: at}
	}
}

func (h *testHost) shiftAfter(i, delta int) {
	for j := i + 1; j < len(h.sels); j++ {
		h.sels[j].Anchor += delta
		h.sels[j].Head += delta
	}
}

func (h *testHost) Newline() {
	for i := len(h.sels) - 1; i >= 0; i-- {
		s := h.sels[i]
		d := h.buf.Bytes()
		ls := lineStart(&text{b: h.buf}, s.Head)
		ind := ls
		for ind < s.Head && isBlank(d[ind]) {
			ind++
		}
		text := "\n" + string(d[ls:ind])
		at, _ := h.buf.Edit(s.Head, s.Head, []byte(text), buffer.Other)
		h.shiftAfter(i, len(text))
		h.sels[i] = buffer.Sel{Anchor: at, Head: at}
	}
}

func (h *testHost) DeleteBack() {
	for i := len(h.sels) - 1; i >= 0; i-- {
		s := h.sels[i]
		if s.Head == 0 {
			continue
		}
		p := prevRune(&text{b: h.buf}, s.Head)
		_, _ = h.buf.Edit(p, s.Head, nil, buffer.Deleting)
		h.shiftAfter(i, p-s.Head)
		h.sels[i] = buffer.Sel{Anchor: p, Head: p}
	}
}

func (h *testHost) DeleteForward() {
	for i := len(h.sels) - 1; i >= 0; i-- {
		s := h.sels[i]
		d := h.buf.Bytes()
		if s.Head >= len(d) {
			continue
		}
		n := nextRune(&text{b: h.buf}, s.Head)
		_, _ = h.buf.Edit(s.Head, n, nil, buffer.Deleting)
		h.shiftAfter(i, s.Head-n)
	}
}

func (h *testHost) Undo() bool {
	at, ok := h.buf.Undo()
	if ok {
		h.sels, h.prim = []buffer.Sel{{Anchor: at, Head: at}}, 0
	}
	return ok
}

func (h *testHost) Redo() bool {
	at, ok := h.buf.Redo()
	if ok {
		h.sels, h.prim = []buffer.Sel{{Anchor: at, Head: at}}, 0
	}
	return ok
}

func (h *testHost) View() (int, int) { return h.top, h.rows }
func (h *testHost) SetTop(line int)  { h.top = line }
func (h *testHost) StepVisible(line, n int) int {
	return min(max(line+n, 0), h.buf.Lines()-1)
}
func (h *testHost) Fold(op FoldOp, line int) { h.folds = append(h.folds, foldCall{op, line}) }
func (h *testHost) FoldRange(l1, l2 int) bool {
	if l2 <= l1 {
		return false
	}
	h.ranges = append(h.ranges, [2]int{l1, l2})
	return true
}
func (h *testHost) TabWidth() int                     { return 8 }
func (h *testHost) Lang() string                      { return h.lang }
func (h *testHost) Path() string                      { return "test.asm" }
func (h *testHost) CompletionOpen() bool              { return h.complete }
func (h *testHost) CompletionKey(Key) bool            { return false }
func (h *testHost) Complete()                         { h.complete = true }
func (h *testHost) SetClipboard(text string)          { h.clip = text }
func (h *testHost) ReadClipboard(f func(text string)) { f(h.clip) }
func (h *testHost) Highlight(m *search.Matcher)       { h.hl = m }
func (h *testHost) Command(c Command)                 { h.cmds = append(h.cmds, c) }
func (h *testHost) Format([]byte) ([]byte, bool)      { return nil, false }

// parseMarked reads a text with "|" for the cursor.
func parseMarked(s string) (string, int) {
	i := strings.IndexByte(s, '|')
	if i < 0 {
		return s, 0
	}
	return s[:i] + s[i+1:], i
}

// marked shows the text with "|" at the primary cursor.
func marked(m *Machine) string {
	d := string(m.buf.Bytes())
	c := min(m.cur(), len(d))
	return d[:c] + "|" + d[c:]
}

func newMachine(t testing.TB, text string) (*Machine, *testHost) {
	t.Helper()
	s, c := parseMarked(text)
	h := newTestHost(s)
	h.sels = []buffer.Sel{{Anchor: c, Head: c}}
	m := New(h, NewShared())
	return m, h
}
