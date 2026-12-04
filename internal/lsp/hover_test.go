package lsp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestParseHoverShapes(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`null`, ""},
		{`{}`, ""},
		{`{"contents":"plain"}`, "plain"},
		{`{"contents":{"kind":"markdown","value":"` + "```c\\nint f(void)\\n```\\n\\nDoc." + `"}}`, "int f(void)\n\nDoc."},
		{`{"contents":{"language":"c","value":"int x"}}`, "int x"},
		{`{"contents":["a",{"language":"c","value":"b"}]}`, "a\n\nb"},
		{`{"contents":[[[["deep"]]]]}`, ""},
		{`{"contents":5}`, ""},
		{`[`, ""},
	} {
		if got := ParseHover(json.RawMessage(c.in)); got != c.want {
			t.Errorf("ParseHover(%s) = %q, want %q", c.in, got, c.want)
		}
	}
	big := `{"contents":"` + strings.Repeat("x", 3*maxHover) + `"}`
	if got := ParseHover(json.RawMessage(big)); len(got) != maxHover {
		t.Errorf("long answer is %d bytes", len(got))
	}
	if got := ParseHover(json.RawMessage(`{"contents":"` + strings.Repeat("y", 5*maxHover) + `"}`)); got != "" {
		t.Errorf("oversized answer kept: %d bytes", len(got))
	}
}

func TestHiddenCode(t *testing.T) {
	if !hiddenCode("array_incomplete_or_sizeless_type", "In included file: array has incomplete element type 'void'") {
		t.Error("the c64.h error is shown")
	}
	if hiddenCode("array_incomplete_or_sizeless_type", "array has incomplete element type 'void'") || hiddenCode("other", "In included file: x") {
		t.Error("a user's error is hidden")
	}
}

func TestManagerHover(t *testing.T) {
	tm := newMgr(t, "ok", nil)
	path := cpath(t, "main.c")
	text := "int main(void) { printf(\"x\"); }\n"
	if err := tm.Hover(path, 0, func(string, error) {}); err != ErrNotReady {
		t.Fatalf("before Open: %v", err)
	}
	if !tm.Open(path, text) {
		t.Fatal("Open refused")
	}
	tm.waitState(StateReady)
	ask := func(off int) string {
		ch := make(chan string, 1)
		if err := tm.Hover(path, off, func(s string, err error) {
			if err != nil {
				s = "error: " + err.Error()
			}
			ch <- s
		}); err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-ch:
			return s
		case <-time.After(10 * time.Second):
			t.Fatal("hover did not finish")
		}
		return ""
	}
	if got := ask(strings.Index(text, "printf")); got != "int printf(const char *)\n\nPrints." {
		t.Errorf("hover = %q", got)
	}
	if got := ask(0); got != "" {
		t.Errorf("hover with nothing = %q", got)
	}
}
