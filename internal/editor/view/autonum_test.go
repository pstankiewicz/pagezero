package view

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
)

// autoHarness is an editor on a BASIC program with the automatic line
// numbers on at step and the caret at the end of the 0-based line.
func autoHarness(t *testing.T, src string, line, step int) *harness {
	h := newHarness(t, src)
	h.ed.SetLanguage("basic")
	h.ed.SetAutoNumber(true, step)
	h.ed.SetCaret(h.ed.Buf.LineEnd(line))
	return h
}

func TestAutoNumberEnter(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		line      int
		step      int
		want      string
	}{
		{"next", "10 print 1", 0, 10, "10 print 1\n20 "},
		{"step", "10 print 1", 0, 5, "10 print 1\n15 "},
		{"step 100", "10 print 1", 0, 100, "10 print 1\n110 "},
		{"before the next line", "10 a\n40 b", 0, 10, "10 a\n20 \n40 b"},
		{"collision uses the midpoint", "10 a\n15 b", 0, 10, "10 a\n12 \n15 b"},
		{"equal next line", "10 a\n20 b", 0, 10, "10 a\n15 \n20 b"},
		{"midpoint of a wider gap", "10 a\n18 b", 0, 10, "10 a\n14 \n18 b"},
		{"no gap", "10 a\n11 b", 0, 10, "10 a\n\n11 b"},
		{"over blank lines", "10 a\n\nrem", 0, 10, "10 a\n20 \n\nrem"},
		{"top of the range", "63995 a", 0, 10, "63995 a\n63997 "},
		{"at the limit", "63999 a", 0, 10, "63999 a\n"},
		{"over the limit", "63990 a", 0, 10, "63990 a\n63995 "},
		{"line not numbered", "rem hi", 0, 10, "rem hi\n"},
		{"too many digits", "123456 a", 0, 10, "123456 a\n"},
		{"leading blanks are kept", "  10 a", 0, 10, "  10 a\n  20 "},
		{"empty numbered line loses the number", "10 a\n20 ", 1, 10, "10 a\n"},
		{"number only", "10 a\n20", 1, 10, "10 a\n"},
		{"blanks after the number", "10 a\n20   ", 1, 10, "10 a\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := autoHarness(t, tc.src, tc.line, tc.step)
			h.press(key.NameReturn, 0)
			if got := h.text(); got != tc.want {
				t.Fatalf("text %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAutoNumberTyping(t *testing.T) {
	h := autoHarness(t, "10 print 1", 0, 10)
	h.press(key.NameReturn, 0)
	h.typeText("print 2")
	h.press(key.NameReturn, 0)
	h.typeText("end")
	if got, want := h.text(), "10 print 1\n20 print 2\n30 end"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
}

func TestAutoNumberEmptyLineEndsTheRun(t *testing.T) {
	h := autoHarness(t, "10 a", 0, 10)
	h.press(key.NameReturn, 0)
	h.press(key.NameReturn, 0) // "20 " only: the number goes
	if got, want := h.text(), "10 a\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	if line, col := h.ed.Caret(); line != 1 || col != 0 {
		t.Fatalf("caret %d:%d, want 1:0", line, col)
	}
	h.press(key.NameReturn, 0) // an empty line has no number to continue
	if got, want := h.text(), "10 a\n\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
}

func TestAutoNumberMiddleOfLine(t *testing.T) {
	for _, tc := range []struct {
		caret int
		want  string
	}{
		{6, "10 pri\nnt 1"},
		{1, "1\n0 print 1"},
		{3, "10 \nprint 1"},
	} {
		h := newHarness(t, "10 print 1")
		h.ed.SetLanguage("basic")
		h.ed.SetAutoNumber(true, 10)
		h.ed.SetCaret(tc.caret)
		h.press(key.NameReturn, 0)
		if got := h.text(); got != tc.want {
			t.Fatalf("caret %d: text %q, want %q", tc.caret, got, tc.want)
		}
	}
}

func TestAutoNumberUndoIsOneStep(t *testing.T) {
	h := autoHarness(t, "10 a\n20 b", 0, 5)
	h.press(key.NameReturn, 0)
	if got, want := h.text(), "10 a\n15 \n20 b"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	h.press("Z", key.ModShortcut)
	if got, want := h.text(), "10 a\n20 b"; got != want {
		t.Fatalf("after undo %q, want %q", got, want)
	}
	h.press("Z", key.ModShortcut|key.ModShift)
	if got, want := h.text(), "10 a\n15 \n20 b"; got != want {
		t.Fatalf("after redo %q, want %q", got, want)
	}
}

func TestAutoNumberEmptyLineUndo(t *testing.T) {
	h := autoHarness(t, "10 a\n20 ", 1, 10)
	h.press(key.NameReturn, 0)
	h.press("Z", key.ModShortcut)
	if got, want := h.text(), "10 a\n20 "; got != want {
		t.Fatalf("after undo %q, want %q", got, want)
	}
}

func TestAutoNumberCRLF(t *testing.T) {
	h := newHarness(t, "10 a\r\n30 b\r\n")
	h.ed.SetLanguage("basic")
	h.ed.SetAutoNumber(true, 10)
	h.ed.SetCaret(h.ed.Buf.LineEnd(0))
	h.press(key.NameReturn, 0)
	if got, want := h.text(), "10 a\n20 \n30 b\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	if h.ed.Buf.EOL() != buffer.CRLF {
		t.Fatalf("line ending %v, want CRLF", h.ed.Buf.EOL())
	}
}

func TestAutoNumberOff(t *testing.T) {
	h := autoHarness(t, "10 a", 0, 10)
	h.ed.SetAutoNumber(false, 10)
	h.press(key.NameReturn, 0)
	if got, want := h.text(), "10 a\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
}

func TestAutoNumberOnlyInBasic(t *testing.T) {
	h := newHarness(t, "10 a")
	h.ed.SetLanguage("asm")
	h.ed.SetAutoNumber(true, 10)
	h.ed.SetCaret(4)
	h.press(key.NameReturn, 0)
	if got, want := h.text(), "10 a\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
}

func TestAutoNumberStepRange(t *testing.T) {
	for _, step := range []int{0, -3, 5000} { // out of range: 10
		h := autoHarness(t, "10 a", 0, step)
		h.press(key.NameReturn, 0)
		if got, want := h.text(), "10 a\n20 "; got != want {
			t.Fatalf("step %d: text %q, want %q", step, got, want)
		}
	}
}

func TestAutoNumberVimInsert(t *testing.T) {
	h := vimHarness(t, "10 a\n40 b")
	h.ed.SetLanguage("basic")
	h.ed.SetAutoNumber(true, 10)
	h.vimType("A<CR>print<Esc>")
	if got, want := h.text(), "10 a\n20 print\n40 b"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
}

func TestAutoNumberVimOpen(t *testing.T) {
	for _, tc := range []struct {
		name, src, keys string
		on              bool
		want            string
	}{
		{"o", "10 a\n40 b", "ox<Esc>", true, "10 a\n20 x\n40 b"},
		{"O", "10 a\n40 b", "jOx<Esc>", true, "10 a\n30 x\n40 b"},
		{"O midpoint", "10 a\n12 b", "jOx<Esc>", true, "10 a\n11 x\n12 b"},
		{"O first line", "30 a", "Ox<Esc>", true, "20 x\n30 a"},
		{"off", "10 a", "ox<Esc>", false, "10 a\nx"},
	} {
		h := vimHarness(t, tc.src)
		h.ed.SetLanguage("basic")
		h.ed.SetAutoNumber(tc.on, 10)
		h.vimType(tc.keys)
		if got := h.text(); got != tc.want {
			t.Fatalf("%s: text %q, want %q", tc.name, got, tc.want)
		}
	}
}
