package lsp

import (
	"encoding/json"
	"path/filepath"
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
	const code, msg = "array_incomplete_or_sizeless_type", "In included file: array has incomplete element type 'void'"
	base := t.TempDir()
	sys := []string{filepath.Join(base, "opt", "cc65", "share", "cc65", "include")}
	cc65 := filepath.Join(sys[0], "c64.h")
	user := filepath.Join(base, "proj", "include", "mine.h")
	if !hiddenCode(code, msg, []string{cc65}, sys) {
		t.Error("the c64.h error is shown")
	}
	if hiddenCode(code, msg, []string{user}, sys) {
		t.Error("an error of a project header is hidden")
	}
	if hiddenCode(code, msg, []string{cc65, user}, sys) {
		t.Error("an error that names a project header is hidden")
	}
	if hiddenCode(code, msg, nil, sys) || hiddenCode(code, msg, []string{cc65}, nil) {
		t.Error("an error with no known header or no toolchain folder is hidden")
	}
	if hiddenCode(code, "array has incomplete element type 'void'", []string{cc65}, sys) || hiddenCode("other", msg, []string{cc65}, sys) {
		t.Error("a user's error is hidden")
	}
	// A folder that only shares a prefix is not inside.
	if hiddenCode(code, msg, []string{sys[0] + "-mine" + string(filepath.Separator) + "x.h"}, sys) {
		t.Error("a sibling folder counts as inside")
	}
}

func TestTextHeaders(t *testing.T) {
	root := filepath.Join(t.TempDir(), "x") + string(filepath.Separator)
	msg := "In included file: array has incomplete element type 'void'\n\n" + root + "c64.h:12:3: note: error occurred here\n" + root + "b.h:140:26:\nnote: x\nnot a path: here\n" + root + "a.h:x:1: note: no"
	got := textHeaders(msg)
	if len(got) != 2 || got[0] != root+"c64.h" || got[1] != root+"b.h" {
		t.Errorf("headers %q", got)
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
