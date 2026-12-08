package view

import (
	"bytes"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/lang/asm"
	"pagezero/internal/syntax"
)

// show renders the text with carets as "|" and selections as "[...]".
func show(e *Editor) string {
	text := e.Buf.Bytes()
	var out strings.Builder
	cs := e.Carets()
	pos := 0
	for _, c := range cs {
		lo, hi := min(c.Anchor, c.Head), max(c.Anchor, c.Head)
		out.Write(text[pos:lo])
		if lo == hi {
			out.WriteByte('|')
		} else {
			out.WriteByte('[')
			out.Write(text[lo:hi])
			out.WriteByte(']')
		}
		pos = hi
	}
	out.Write(text[pos:])
	return out.String()
}

// setMarked sets the text and the carets from a string with "|" for carets
// and "[...]" for selections.
func (h *harness) setMarked(marked string) {
	h.t.Helper()
	var text []byte
	var sels []buffer.Sel
	open := -1
	for i := 0; i < len(marked); i++ {
		switch c := marked[i]; {
		case c == '|':
			sels = append(sels, buffer.Sel{Anchor: len(text), Head: len(text)})
		case c == '[':
			open = len(text)
		case c == ']':
			sels = append(sels, buffer.Sel{Anchor: open, Head: len(text)})
		default:
			text = append(text, c)
		}
	}
	h.ed.Buf = buffer.New(text)
	h.ed.Close()
	h.ed.unlisten = h.ed.Buf.AddOnChange(h.ed.onChange)
	h.ed.HL.Reset()
	h.ed.SetCarets(sels)
	h.frame()
}

func (h *harness) check(want string) {
	h.t.Helper()
	if got := show(h.ed); got != want {
		h.t.Fatalf("got  %q\nwant %q", got, want)
	}
}

// point returns the widget position of a line and display column.
func (h *harness) point(line, col int) f32.Point {
	e := h.ed
	row := e.visIndex(line) - e.visIndex(e.top)
	return f32.Pt(float32(e.gutterW)+float32(col)*float32(e.advance)/64+1, float32(row*e.lineH+e.lineH/2))
}

func (h *harness) click(line, col int, mods key.Modifiers) {
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: h.point(line, col), Modifiers: mods})
	h.frame()
}

func (h *harness) drag(line, col int, mods key.Modifiers) {
	h.router.Queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: h.point(line, col), Modifiers: mods})
	h.frame()
}

func (h *harness) release() {
	h.router.Queue(pointer.Event{Kind: pointer.Release, Buttons: pointer.ButtonPrimary})
	h.frame()
}

func TestAddCaretsAndTyping(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start string
		do    func(h *harness)
		want  string
	}{
		{"type at three carets", "|a\n|b\n|c", func(h *harness) { h.typeText("x") }, "x|a\nx|b\nx|c"},
		{"type replaces selections", "[ab] [cd]", func(h *harness) { h.typeText("x") }, "x| x|"},
		{"backspace", "a|b\nc|d", func(h *harness) { h.press(key.NameDeleteBackward, 0) }, "|b\n|d"},
		{"delete", "a|b\nc|d", func(h *harness) { h.press(key.NameDeleteForward, 0) }, "a|\nc|"},
		{"backspace at start of text is a no-op for that caret", "|ab\nc|d", func(h *harness) { h.press(key.NameDeleteBackward, 0) }, "|ab\n|d"},
		{"backspace of adjacent carets merges them", "a|b|c", func(h *harness) { h.press(key.NameDeleteBackward, 0) }, "|c"},
		{"delete word", "foo| bar|", func(h *harness) { h.press(key.NameDeleteBackward, key.ModShortcutAlt) }, "| |"},
		{"overlapping word deletes merge", "ab cd|e| fg", func(h *harness) { h.press(key.NameDeleteBackward, key.ModShortcutAlt) }, "ab | fg"},
		{"enter keeps each indent", "\ta|\n  b|", func(h *harness) { h.press(key.NameReturn, 0) }, "\ta\n\t|\n  b\n  |"},
		{"tab", "|a\n|b", func(h *harness) { h.press(key.NameTab, 0) }, "\t|a\n\t|b"},
		{"home and end", "ab|c\nde|f", func(h *harness) { h.press(key.NameEnd, 0) }, "abc|\ndef|"},
		{"home", "  ab|c\n  de|f", func(h *harness) { h.press(key.NameHome, 0) }, "  |abc\n  |def"},
		{"left", "a|bc\nd|ef", func(h *harness) { h.press(key.NameLeftArrow, 0) }, "|abc\n|def"},
		{"left collapses selections", "[ab]c\n[de]f", func(h *harness) { h.press(key.NameLeftArrow, 0) }, "|abc\n|def"},
		{"word right", "|foo bar\n|baz qux", func(h *harness) { h.press(key.NameRightArrow, key.ModShortcutAlt) }, "foo |bar\nbaz |qux"},
		{"extend selection", "|ab\n|cd", func(h *harness) { h.press(key.NameRightArrow, key.ModShift) }, "[a]b\n[c]d"},
		{"down keeps columns", "ab|c\ndefgh\ni", func(h *harness) {
			h.press(key.NameDownArrow, 0)
		}, "abc\nde|fgh\ni"},
		{"up and down merge carets", "|a\nb|", func(h *harness) { h.press(key.NameDownArrow, 0); h.press(key.NameUpArrow, 0) }, "|a|\nb"},
		{"carets merge when they meet", "a|b|c", func(h *harness) { h.press(key.NameLeftArrow, 0) }, "|a|bc"},
		{"carets that become equal merge", "|a|", func(h *harness) { h.press(key.NameRightArrow, 0); h.press(key.NameRightArrow, 0) }, "a|"},
		{"escape back to one caret", "|a\n|b\n|c", func(h *harness) { h.press(key.NameEscape, 0) }, "a\nb\n|c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "")
			h.setMarked(tc.start)
			tc.do(h)
			h.check(tc.want)
		})
	}
}

func TestPrimaryCaretKeptWhenEscaping(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|a\n|b\n|c")
	h.ed.SetCarets([]buffer.Sel{sel(0, 0), sel(2, 2), sel(4, 4)})
	h.ed.AddCaret(1) // becomes the primary caret
	h.press(key.NameEscape, 0)
	if got := h.ed.CaretOffset(); got != 1 || h.ed.CaretCount() != 1 {
		t.Fatalf("caret %d, count %d; want 1, 1", got, h.ed.CaretCount())
	}
}

func TestEscapeWithOneCaretIsReported(t *testing.T) {
	h := newHarness(t, "x")
	h.press(key.NameEscape, 0)
	ev := h.ed.Events()
	if len(ev) != 1 {
		t.Fatalf("events %v", ev)
	}
	if _, ok := ev[0].(EscapeEvent); !ok {
		t.Fatalf("event %T", ev[0])
	}
}

func TestAltClickAddsAndRemovesCarets(t *testing.T) {
	h := newHarness(t, "abc\ndef\nghi")
	h.click(0, 1, 0)
	h.click(1, 2, key.ModAlt)
	h.click(2, 3, key.ModAlt)
	h.release()
	h.check("a|bc\nde|f\nghi|")
	h.click(1, 2, key.ModAlt) // on an existing caret: removes it
	h.release()
	h.check("a|bc\ndef\nghi|")
	h.click(2, 0, 0) // a plain click goes back to one caret
	h.release()
	h.check("abc\ndef\n|ghi")
}

func TestAltClickDragSelects(t *testing.T) {
	h := newHarness(t, "abc def\nghi jkl")
	h.click(0, 0, 0)
	h.release()
	h.click(1, 0, key.ModAlt)
	h.drag(1, 3, key.ModAlt)
	h.release()
	h.check("|abc def\n[ghi] jkl")
}

func TestCaretsAboveBelow(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("abc\nde|f\nghijk\n\nlm")
	h.press(key.NameDownArrow, key.ModCtrl|key.ModAlt)
	h.check("abc\nde|f\ngh|ijk\n\nlm")
	h.press(key.NameDownArrow, key.ModCtrl|key.ModAlt)
	h.check("abc\nde|f\ngh|ijk\n|\nlm")
	h.press(key.NameUpArrow, key.ModCtrl|key.ModAlt)
	h.check("ab|c\nde|f\ngh|ijk\n|\nlm")
	h.typeText("-")
	h.check("ab-|c\nde-|f\ngh-|ijk\n-|\nlm")
}

func TestAddNextOccurrence(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("foo bar foo|\nbaz foo")
	h.press("D", key.ModShortcut) // selects the word
	h.check("foo bar [foo]\nbaz foo")
	h.press("D", key.ModShortcut)
	h.check("foo bar [foo]\nbaz [foo]")
	h.press("D", key.ModShortcut) // wraps around
	h.check("[foo] bar [foo]\nbaz [foo]")
	h.press("D", key.ModShortcut) // nothing left
	h.check("[foo] bar [foo]\nbaz [foo]")
	h.typeText("x")
	h.check("x| bar x|\nbaz x|")
}

func TestSelectAllOccurrences(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("ab|c abc\nabcabc")
	h.press("L", key.ModShortcut|key.ModShift)
	// The word at the caret is selected; "abcabc" holds two occurrences.
	h.check("[abc] [abc]\n[abc][abc]")
	h.press("A", key.ModShortcut)
	h.press("L", key.ModShortcut|key.ModShift) // a selection of everything: one match
	if h.ed.CaretCount() != 1 {
		t.Fatalf("%d carets", h.ed.CaretCount())
	}
}

func TestSelectAllOccurrencesDenseAndChunked(t *testing.T) {
	// More matches than fit in one search chunk, some across chunk edges.
	src := strings.Repeat("aaaa ", 40000)
	h := newHarness(t, src)
	h.ed.SetCarets([]buffer.Sel{sel(0, 2)})
	h.ed.SelectAllOccurrences()
	if want := 40000 * 2; h.ed.CaretCount() != want {
		t.Fatalf("%d carets, want %d", h.ed.CaretCount(), want)
	}
}

func TestPasteDistribution(t *testing.T) {
	for _, tc := range []struct {
		name, start, clip, want string
	}{
		{"one line per caret", "|\n|\n|", "a\nb\nc", "a|\nb|\nc|"},
		{"trailing newline is ignored", "|\n|", "a\nb\n", "a|\nb|"},
		{"line count differs: whole text everywhere", "|\n|", "a\nb\nc", "a\nb\nc|\na\nb\nc|"},
		{"single line everywhere", "|x\n|y", "z", "z|x\nz|y"},
		{"selections are replaced", "[x]\n[y]", "1\n2", "1|\n2|"},
		{"CRLF clipboard", "|\n|", "a\r\nb", "a|\nb|"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "")
			h.setMarked(tc.start)
			h.ed.pasteText([]byte(tc.clip))
			h.check(tc.want)
		})
	}
}

func TestCopyJoinsSelections(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("[ab]c [de]f |x")
	if got := string(h.ed.selectedText()); got != "ab\nde" {
		t.Fatalf("copied %q", got)
	}
	h.ed.cutSelections()
	h.check("|c |f x")
}

func TestUndoRestoresCarets(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("[ab]c\nd|e\n[f]g")
	h.typeText("X")
	h.check("X|c\ndX|e\nX|g")
	h.press("Z", key.ModShortcut)
	h.check("[ab]c\nd|e\n[f]g")
	if got := h.text(); got != "abc\nde\nfg" {
		t.Fatalf("text %q", got)
	}
	h.press("Z", key.ModShortcut|key.ModShift)
	h.check("X|c\ndX|e\nX|g")
	// Redo then undo again.
	h.press("Z", key.ModShortcut)
	h.check("[ab]c\nd|e\n[f]g")
}

func TestOneKeystrokeIsOneUndoStep(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|a\n|b\n|c")
	h.press(key.NameReturn, 0) // an edit per caret, one step
	h.press("Z", key.ModShortcut)
	if got := h.text(); got != "a\nb\nc" {
		t.Fatalf("after one undo %q", got)
	}
	h.check("|a\n|b\n|c")
}

func TestTypedWordWithCaretsUndoesAsOne(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|a\n|b")
	for _, s := range []string{"x", "y", "z"} {
		h.typeText(s)
	}
	if got := h.text(); got != "xyza\nxyzb" {
		t.Fatalf("text %q", got)
	}
	h.press("Z", key.ModShortcut)
	if got := h.text(); got != "a\nb" {
		t.Fatalf("after undo %q", got)
	}
	h.check("|a\n|b")
}

func TestCRLFKeptWithCarets(t *testing.T) {
	h := newHarness(t, "")
	h.ed.Buf = buffer.New([]byte("a\r\nb\r\nc\r\n"))
	h.ed.Close()
	h.ed.unlisten = h.ed.Buf.AddOnChange(h.ed.onChange)
	h.ed.HL.Reset()
	h.ed.SetCarets([]buffer.Sel{sel(1, 1), sel(3, 3), sel(5, 5)})
	h.frame()
	encoded := func() string {
		var out bytes.Buffer
		if err := h.ed.Buf.Encode(&out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	want := func(step, s string) {
		t.Helper()
		if got := encoded(); got != s {
			t.Fatalf("%s: %q, want %q", step, got, s)
		}
	}
	h.typeText("x")
	want("type", "ax\r\nbx\r\ncx\r\n")
	h.press(key.NameReturn, 0)
	want("enter", "ax\r\n\r\nbx\r\n\r\ncx\r\n\r\n")
	h.ed.pasteText([]byte("p\r\nq\rr\r\ns")) // CRLF and a lone CR in the clipboard
	full := "ax\r\np\r\nq\r\nr\r\ns\r\nbx\r\np\r\nq\r\nr\r\ns\r\ncx\r\np\r\nq\r\nr\r\ns\r\n"
	want("paste", full)
	h.press(key.NameDeleteBackward, 0)
	want("backspace", strings.ReplaceAll(full, "s\r\n", "\r\n"))
	for _, s := range []string{
		full,
		"ax\r\n\r\nbx\r\n\r\ncx\r\n\r\n",
		"ax\r\nbx\r\ncx\r\n",
		"a\r\nb\r\nc\r\n",
	} {
		h.press("Z", key.ModShortcut)
		want("undo", s)
	}
	if h.ed.Buf.EOL() != buffer.CRLF {
		t.Fatalf("eol %v", h.ed.Buf.EOL())
	}
	h.check("a|\nb|\nc|\n")
}

func TestColumnSelectionTabsAndShortLines(t *testing.T) {
	for _, tc := range []struct {
		name       string
		text       string
		a, h       [2]int // line, display column
		want       string
		typeAfter  string
		wantTyping string
	}{
		{"plain", "abcdef\nabcdef\nabcdef", [2]int{0, 1}, [2]int{2, 3}, "a[bc]def\na[bc]def\na[bc]def", "X", "aX|def\naX|def\naX|def"},
		{"short line gets an empty caret at its end", "abcdef\nab\nabcdef", [2]int{0, 3}, [2]int{2, 5}, "abc[de]f\nab|\nabc[de]f", "X", "abcX|f\nabX|\nabcX|f"},
		{"empty box is a column of carets", "abc\nabc", [2]int{0, 2}, [2]int{1, 2}, "ab|c\nab|c", "-", "ab-|c\nab-|c"},
		{"tab counts as its columns", "\tab\n12345678ab\n   x", [2]int{0, 8}, [2]int{2, 10}, "\t[ab]\n12345678[ab]\n   x|", "", ""},
		{"edge inside a tab goes to the nearer side", "a\tb\nabcdefghb", [2]int{0, 6}, [2]int{1, 6}, "a\t|b\nabcdef|ghb", "", ""},
		{"reversed corners", "abcd\nabcd", [2]int{1, 3}, [2]int{0, 1}, "a[bc]d\na[bc]d", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.text)
			h.ed.ColumnSelect(tc.a[0], tc.a[1], tc.h[0], tc.h[1])
			h.check(tc.want)
			if tc.typeAfter != "" {
				h.typeText(tc.typeAfter)
				h.check(tc.wantTyping)
			}
		})
	}
}

func TestColumnSelectionPrimaryIsMovingCorner(t *testing.T) {
	h := newHarness(t, "abc\nabc\nabc")
	h.ed.ColumnSelect(0, 1, 2, 2)
	if line, _ := h.ed.Caret(); line != 2 {
		t.Fatalf("primary caret on line %d, want 2", line)
	}
}

func TestColumnSelectionByMouse(t *testing.T) {
	h := newHarness(t, "abcdef\nabcdef\nabcdef")
	h.click(0, 1, key.ModAlt|key.ModShift)
	h.drag(2, 4, key.ModAlt|key.ModShift)
	h.release()
	h.check("a[bcd]ef\na[bcd]ef\na[bcd]ef")
	h.typeText("-")
	h.check("a-|ef\na-|ef\na-|ef")
}

func TestColumnSelectionByKeyboard(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("a|bcd\nabcd\nabcd")
	mods := key.ModAlt | key.ModShift
	if isMac() {
		mods |= key.ModShortcut
	}
	h.press(key.NameDownArrow, mods)
	h.press(key.NameDownArrow, mods)
	h.press(key.NameRightArrow, mods)
	h.press(key.NameRightArrow, mods)
	h.check("a[bc]d\na[bc]d\na[bc]d")
	h.press(key.NameLeftArrow, mods)
	h.check("a[b]cd\na[b]cd\na[b]cd")
	h.press(key.NameUpArrow, mods)
	h.check("a[b]cd\na[b]cd\nabcd")
	h.press(key.NameEscape, 0)
	if h.ed.CaretCount() != 1 {
		t.Fatalf("%d carets after Esc", h.ed.CaretCount())
	}
}

// BenchmarkHundredCarets types, deletes and moves with 100 carets in a large
// file: one keystroke must stay cheap.
func BenchmarkHundredCarets(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 30000; i++ {
		sb.WriteString("        lda #$00 ; line of text for the benchmark\n")
	}
	h := newHarness(b, sb.String())
	step := h.ed.Buf.Lines() / 100
	var sels []buffer.Sel
	for i := 0; i < 100; i++ {
		off := h.ed.Buf.LineStart(i*step) + 12
		sels = append(sels, buffer.Sel{Anchor: off, Head: off})
	}
	h.ed.SetCarets(sels)
	h.ed.SetMinimap(true)
	h.frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.ed.InsertText("x")
		h.frame()
		h.press(key.NameDeleteBackward, 0)
	}
}

func TestHundredCaretsFast(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 30000; i++ {
		sb.WriteString("        lda #$00 ; line of text for the test\n")
	}
	h := newHarness(t, sb.String())
	var sels []buffer.Sel
	for i := 0; i < 100; i++ {
		off := h.ed.Buf.LineStart(i*300) + 12
		sels = append(sels, buffer.Sel{Anchor: off, Head: off})
	}
	h.ed.SetCarets(sels)
	h.frame()
	start := time.Now()
	for i := 0; i < 20; i++ {
		h.typeText("x")
	}
	per := time.Since(start) / 20
	if per > 100*time.Millisecond { // loose: only catches an accidental quadratic
		t.Fatalf("a keystroke with 100 carets takes %v", per)
	}
	if got := h.ed.Buf.Lines(); got != 30001 {
		t.Fatalf("lines %d", got)
	}
}

func isMac() bool { return runtime.GOOS == "darwin" }

func sel(anchor, head int) buffer.Sel { return buffer.Sel{Anchor: anchor, Head: head} }

// TestHighlightFollowsMultiCaretEdits edits at several places at once, with
// block comments that open and close, and compares the colours with a fresh
// lexer over the same text.
func TestHighlightFollowsMultiCaretEdits(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 400; i++ {
		sb.WriteString("        lda #$00 ; x\nlabel:\n")
	}
	h := newHarness(t, sb.String())
	h.ed.HL.LexAll(h.ed.Buf)
	check := func(step string) {
		t.Helper()
		fresh := syntax.NewHighlighter(asm.Lexer{})
		for i := 0; i < h.ed.Buf.Lines(); i++ {
			got := h.ed.HL.Line(h.ed.Buf, i, nil)
			want := fresh.Line(h.ed.Buf, i, nil)
			if !slices.Equal(got, want) {
				t.Fatalf("%s: line %d: got %v, want %v", step, i, got, want)
			}
		}
	}
	var sels []buffer.Sel
	for _, l := range []int{3, 40, 41, 200, 500, 790} {
		off := h.ed.Buf.LineStart(l)
		sels = append(sels, sel(off, off))
	}
	h.ed.SetCarets(sels)
	h.typeText("/*")
	check("open comments")
	h.press(key.NameReturn, 0)
	check("newlines")
	h.typeText("*/")
	check("close comments")
	h.press("Z", key.ModShortcut)
	check("undo")
	h.press("Z", key.ModShortcut)
	check("undo again")
	h.press("Z", key.ModShortcut)
	check("undo a third time")
}

// Add Caret Below is Alt+Down on Windows and Linux (Ctrl+Alt+Down is
// the desktop's, but works where it arrives) and Cmd+Alt+Down on a Mac, where
// the IDE's keys use no Control key; a Mac takes Ctrl+Alt+Down as well.
func TestAddCaretBelowKeys(t *testing.T) {
	mods := []key.Modifiers{key.ModCtrl | key.ModAlt}
	if runtime.GOOS == "darwin" {
		mods = append(mods, key.ModCommand|key.ModAlt)
	} else {
		mods = append(mods, key.ModAlt)
	}
	for _, m := range mods {
		h := newHarness(t, "")
		h.setMarked("a|b\ncd")
		h.press(key.NameDownArrow, m)
		h.check("a|b\nc|d")
	}
}
