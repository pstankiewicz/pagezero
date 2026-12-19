package view

import (
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/snippet"
)

func tpl(t *testing.T, body string) *snippet.Template {
	t.Helper()
	tp, err := snippet.ParseBody(body)
	if err != nil {
		t.Fatal(err)
	}
	return tp
}

func TestSnippetStopsMirrorsAndUndo(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("  |")
	if !h.ed.InsertSnippet(tpl(t, "ldx #${1:0}\n${2:lp}:\n  $0\n  bne ${2:lp}")) {
		t.Fatal("not inserted")
	}
	// The indent of the line goes on the other lines; the first stop is selected.
	h.check("  ldx #[0]\n  lp:\n    \n    bne lp")
	if !h.ed.SnippetActive() {
		t.Fatal("not active")
	}
	h.typeText("8")
	h.check("  ldx #8|\n  lp:\n    \n    bne lp")
	h.press(key.NameTab, 0)
	h.check("  ldx #8\n  [lp]:\n    \n    bne [lp]")
	// Typing edits both copies.
	h.typeText("go")
	h.check("  ldx #8\n  go|:\n    \n    bne go|")
	if h.ed.CaretCount() != 2 {
		t.Fatalf("carets %d", h.ed.CaretCount())
	}
	h.press(key.NameTab, 0) // the final stop: the mode ends
	h.check("  ldx #8\n  go:\n    |\n    bne go")
	if h.ed.SnippetActive() {
		t.Fatal("still active at the final stop")
	}
	// Tab is a tab again.
	h.press(key.NameTab, 0)
	h.check("  ldx #8\n  go:\n    \t|\n    bne go")
}

func TestSnippetBackAndEscape(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|")
	h.ed.InsertSnippet(tpl(t, "${1:a} ${2:b} ${3:c}"))
	h.check("[a] b c")
	h.press(key.NameTab, 0)
	h.press(key.NameTab, 0)
	h.check("a b [c]")
	h.press(key.NameTab, key.ModShift)
	h.check("a [b] c")
	h.press(key.NameTab, key.ModShift)
	h.press(key.NameTab, key.ModShift) // stays on the first stop
	h.check("[a] b c")
	h.press(key.NameEscape, 0)
	if h.ed.SnippetActive() {
		t.Fatal("Escape did not end the mode")
	}
	h.check("[a] b c") // one cursor, selection kept
	if len(h.ed.Events()) != 0 {
		t.Fatal("Escape of a snippet must not reach the owner")
	}
}

func TestSnippetOneUndoStep(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("x |y")
	h.ed.InsertSnippet(tpl(t, "A${1:b}C"))
	h.check("x A[b]Cy")
	h.press("Z", key.ModShortcut)
	h.check("x |y")
	if h.ed.SnippetActive() {
		t.Fatal("undo must end the mode")
	}
	h.press("Z", key.ModShortcut) // nothing more to undo of the snippet
}

func TestSnippetReplacesSelection(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("a [zz] b")
	h.ed.InsertSnippet(tpl(t, "<$1>$0"))
	h.check("a <|> b")
}

func TestSnippetEndsWhenCaretLeaves(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("first\n|")
	h.ed.InsertSnippet(tpl(t, "${1:a} ${2:b}"))
	h.ed.SetCaret(0)
	h.frame()
	if h.ed.SnippetActive() {
		t.Fatal("moving out must end the mode")
	}
	h.setMarked("first\n|")
	h.ed.InsertSnippet(tpl(t, "${1:a} ${2:b}"))
	h.press(key.NameUpArrow, 0)
	h.frame()
	if h.ed.SnippetActive() {
		t.Fatal("arrow out must end the mode")
	}
}

func TestSnippetStopsFollowEditsAbove(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|")
	h.ed.InsertSnippet(tpl(t, "${1:a}\n${2:b}"))
	// Another view of the buffer inserts text before the snippet.
	if _, err := h.ed.Buf.Edit(0, 0, []byte("zz\n"), buffer.Other); err != nil {
		t.Fatal(err)
	}
	h.press(key.NameTab, 0)
	h.check("zz\na\n[b]")
}

func TestSnippetChoices(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|")
	h.ed.InsertSnippet(tpl(t, "x ${1|red,green,blue|} y"))
	h.check("x [red] y")
	h.press(key.NameDownArrow, 0)
	h.check("x [green] y")
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	h.check("x [red] y")
	h.press(key.NameUpArrow, 0)
	h.check("x [blue] y")
}

func TestSnippetCRLFFileStaysCRLF(t *testing.T) {
	h := newHarness(t, "")
	h.ed.Buf = buffer.New([]byte("a\r\n"))
	h.ed.Close()
	h.ed.unlisten = h.ed.Buf.AddOnChange(h.ed.onChange)
	h.ed.SetCaret(1)
	h.ed.InsertSnippet(tpl(t, "1\n2"))
	var out []byte
	w := &sliceWriter{&out}
	if err := h.ed.Buf.Save(w); err != nil {
		t.Fatal(err)
	}
	if string(out) != "a1\r\n2\r\n" {
		t.Fatalf("saved %q", out)
	}
}

type sliceWriter struct{ b *[]byte }

func (w *sliceWriter) Write(p []byte) (int, error) { *w.b = append(*w.b, p...); return len(p), nil }

func TestSnippetCompletion(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("lo|")
	h.ed.Snippets = func() []CompletionItem {
		return []CompletionItem{{Label: "loop", Detail: "snippet", Insert: "loop", Snippet: tpl(t, "ldx #${1:0}\nloop")}}
	}
	h.ed.ShowCompletion([]CompletionItem{{Label: "lookup", Insert: "lookup"}}, 0)
	if !h.ed.CompletionOpen() || len(h.ed.cmp.items) != 2 {
		t.Fatalf("popup %+v", h.ed.cmp)
	}
	h.typeText("o")
	h.typeText("p")
	// The whole prefix is typed: the snippet is still offered.
	if !h.ed.CompletionOpen() || len(h.ed.cmp.items) != 1 || h.ed.cmp.items[0].Snippet == nil {
		t.Fatalf("popup %+v", h.ed.cmp)
	}
	h.press(key.NameTab, 0)
	h.check("ldx #[0]\nloop")
	if !h.ed.SnippetActive() {
		t.Fatal("not active")
	}
	// Not offered after a dot.
	h.setMarked("a.|")
	h.ed.ShowCompletion(nil, 2)
	if h.ed.CompletionOpen() {
		t.Fatal("snippets after a dot")
	}
}

func TestSnippetNotInReadOnlyOrVimNormal(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|")
	h.ed.Buf.SetReadOnly(true)
	if h.ed.InsertSnippet(tpl(t, "x")) {
		t.Fatal("inserted into a read only text")
	}
	h.ed.Buf.SetReadOnly(false)
	v := vimHarness(t, "")
	if v.ed.SnippetOK() {
		t.Fatal("normal mode")
	}
	v.vimType("i")
	if !v.ed.SnippetOK() {
		t.Fatal("insert mode")
	}
}

func TestSnippetVimInsertTab(t *testing.T) {
	h := vimHarness(t, "")
	h.vimType("i")
	h.ed.InsertSnippet(tpl(t, "${1:a} ${2:b}"))
	h.check("[a] b")
	h.press(key.NameTab, 0)
	h.check("a [b]")
	h.vimType("x")
	h.check("a x|")
	h.press(key.NameTab, 0) // the final stop
	h.vimType("<Esc>")
	if h.ed.SnippetActive() {
		t.Fatal("active")
	}
}
