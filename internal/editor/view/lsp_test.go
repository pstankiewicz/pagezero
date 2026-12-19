package view

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"
)

func TestCompletionTypeFilterAccept(t *testing.T) {
	h := newHarness(t, "int main() {\n  \n}\n")
	h.ed.SetCaret(len("int main() {\n  "))
	h.typeText("p")
	h.typeText("r")
	var asked bool
	for _, ev := range h.ed.Events() {
		if c, ok := ev.(CompleteEvent); ok && c.Auto {
			asked = true
		}
	}
	if !asked {
		t.Fatal("typing a word of two letters did not ask for completions")
	}
	anchor := h.ed.WordStart(h.ed.CaretOffset())
	if anchor != len("int main() {\n  ") {
		t.Fatalf("word start %d", anchor)
	}
	h.ed.ShowCompletion([]CompletionItem{
		{Label: "printf(const char *, ...)", Detail: "int", Insert: "printf"},
		{Label: "putchar(int)", Insert: "putchar"},
		{Label: "Print", Insert: "Print"},
	}, anchor)
	if !h.ed.CompletionOpen() || len(h.ed.cmp.items) != 2 {
		t.Fatalf("popup %+v", h.ed.cmp)
	}
	h.frame() // draws the popup
	// Typing narrows the list...
	h.typeText("i")
	if len(h.ed.cmp.items) != 2 { // printf, Print... "pri" matches both ignoring case
		t.Fatalf("items %+v", h.ed.cmp.items)
	}
	h.typeText("n")
	h.typeText("t")
	if len(h.ed.cmp.items) != 2 || h.ed.cmp.items[0].Insert != "printf" {
		t.Fatalf("items %+v", h.ed.cmp.items)
	}
	// ... Down selects the second, Enter takes it (no newline is typed).
	h.press(key.NameDownArrow, 0)
	h.press(key.NameReturn, 0)
	if got, want := h.text(), "int main() {\n  Print\n}\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	if h.ed.CompletionOpen() {
		t.Fatal("popup still open")
	}
	// Undo takes the whole completion back to what was typed.
	h.press("Z", key.ModShortcut)
	if got, want := h.text(), "int main() {\n  print\n}\n"; got != want {
		t.Fatalf("after undo %q, want %q", got, want)
	}
}

func TestCompletionClosesOnEscapeAndOtherChars(t *testing.T) {
	h := newHarness(t, "x")
	h.ed.SetCaret(1)
	items := []CompletionItem{{Label: "xray", Insert: "xray"}}
	h.ed.ShowCompletion(items, 0)
	if !h.ed.CompletionOpen() {
		t.Fatal("not open")
	}
	h.press(key.NameEscape, 0)
	if h.ed.CompletionOpen() {
		t.Fatal("Escape did not close")
	}
	if len(h.ed.Events()) != 0 {
		t.Fatal("Escape escaped to the owner while the popup was open")
	}
	h.ed.ShowCompletion(items, 0)
	h.typeText("(")
	if h.ed.CompletionOpen() {
		t.Fatal("a non-word character did not close it")
	}
	// Nothing to offer: it never opens.
	h.ed.ShowCompletion([]CompletionItem{{Label: "zzz", Insert: "zzz"}}, 0)
	if h.ed.CompletionOpen() {
		t.Fatal("opened with no matching item")
	}
}

func TestCtrlSpaceAsksAndSquigglesDraw(t *testing.T) {
	h := newHarness(t, "int é = ;\nint x;\n")
	h.ed.Squiggles = func(line int, dst []Squiggle) []Squiggle {
		switch line {
		case 0:
			return append(dst, Squiggle{Start: len("int "), End: len("int é"), Severity: SquiggleError})
		case 1:
			return append(dst, Squiggle{Start: 4, End: -1, Severity: SquiggleWarning}, Squiggle{Start: 99, End: 120})
		}
		return dst
	}
	h.frame()
	h.press(key.NameSpace, key.ModCtrl)
	got := h.ed.Events()
	if len(got) != 1 || got[0] != (CompleteEvent{}) {
		t.Fatalf("events %v", got)
	}
	// The popup, squiggles and a tall scale all draw without trouble.
	h.scale = 2
	h.ed.ShowCompletion([]CompletionItem{{Label: "a", Insert: "a"}}, 0)
	h.frame()
}

func TestCompletionPopupFitsALowPane(t *testing.T) {
	var items []CompletionItem
	for i := 0; i < 15; i++ {
		s := "item" + string(rune('a'+i))
		items = append(items, CompletionItem{Label: s, Insert: s})
	}
	for _, height := range []int{150, 200} {
		for _, line := range []int{0, 2, 5} {
			src := strings.Repeat("\n", line) + "it\n\n\n\n\n\n\n\n"
			h := newHarness(t, src)
			h.size = image.Pt(800, height)
			h.frame()
			h.ed.SetCaret(line + 2)
			h.ed.ShowCompletion(items, line)
			h.frame()
			n, below, _ := h.ed.completionBox()
			_, row, _ := h.ed.screenPos(h.ed.CaretOffset(), h.ed.prim().end)
			room := height - (row+1)*h.ed.lineH
			if !below {
				room = row * h.ed.lineH
			}
			if n < 1 || n > popupRows || (room >= h.ed.lineH && n*h.ed.lineH > room) {
				t.Fatalf("h=%d line=%d: rows %d below=%v room %d", height, line, n, below, room)
			}
			// Walk to the end and back: the selection is always in the rows drawn.
			keys := []key.Name{key.NameDownArrow, key.NameDownArrow, key.NamePageDown, key.NameDownArrow, key.NamePageDown, key.NameUpArrow, key.NamePageUp}
			for i := 0; i < 20; i++ {
				keys = append(keys, key.NameDownArrow)
			}
			for _, k := range keys {
				h.press(k, 0)
				c := h.ed.cmp
				n := h.ed.completionRows()
				if c.sel < c.top || c.sel >= c.top+n {
					t.Fatalf("h=%d line=%d after %s: sel %d, top %d, rows %d", height, line, k, c.sel, c.top, n)
				}
				h.frame()
				if c.sel < c.top || c.sel >= c.top+h.ed.completionRows() {
					t.Fatalf("h=%d line=%d: drawn rows miss the selection", height, line)
				}
			}
		}
	}
}
