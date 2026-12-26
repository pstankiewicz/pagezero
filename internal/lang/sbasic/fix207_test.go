package sbasic

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
)

// A SUB named like a string variable (sub title, title$) must not stop the
// variable from being shortened: BASIC V2 would read title$ as TI$.
func TestSubNameDoesNotHideVariable(t *testing.T) {
	src := "title$ = \"x\"\nprint title$\ncall title\nend\nsub title\n  print 1\nend sub\n"
	res, ds := compile(src)
	if HasErrors(ds) {
		t.Fatalf("errors: %v", ds)
	}
	if strings.Contains(strings.ToLower(res.Text), "title") {
		t.Fatalf("long name emitted:\n%s", res.Text)
	}
	if got := res.Names["title"]; got == "" || len(got) > 2 || got == "ti" {
		t.Errorf("title -> %q", got)
	}
}

func TestSubNameAndNumericVariable(t *testing.T) {
	src := "title% = 4\nprint title%\ncall title\nend\nsub title\n  print 1\nend sub\n"
	res, ds := compile(src)
	if HasErrors(ds) {
		t.Fatalf("errors: %v", ds)
	}
	if strings.Contains(strings.ToLower(res.Text), "title") {
		t.Fatalf("long name emitted:\n%s", res.Text)
	}
}

// checkEmitted is the last line of defence: feed it names the mapper would
// never produce.
func TestCheckEmitted(t *testing.T) {
	cases := []struct {
		src, mapped, key string
	}{
		{"title$", "title", "sb_emit_long"},
		{"clock$", "ti", "sb_emit_reserved"},
		{"state", "st", "sb_emit_reserved"},
		{"total", "total", "sb_emit_long"},
		{"form", "or", "sb_emit_keyword"},
		{"abc", "zz", ""},
	}
	for _, tc := range cases {
		stm := stem(tc.src)
		c := &compiler{
			dialect:  basic.V2,
			names:    map[string]string{stm: tc.mapped},
			labelTok: map[string]tok{},
			items:    []item{{toks: []tok{{kind: kName, text: tc.src, line: 4}}}},
		}
		c.checkEmitted()
		switch {
		case tc.key == "" && len(c.diags) != 0:
			t.Errorf("%s: unexpected %v", tc.src, c.diags)
		case tc.key != "" && (len(c.diags) != 1 || c.diags[0].Key != tc.key || c.diags[0].Severity != Error):
			t.Errorf("%s: want %s, got %v", tc.src, tc.key, c.diags)
		case tc.key != "" && (c.diags[0].Args[0] != tc.src || c.diags[0].Pos.Line != 5):
			t.Errorf("%s: args/pos %v", tc.src, c.diags[0])
		}
	}
}

// The system variables stay legal when written as such.
func TestCheckEmittedSystemNames(t *testing.T) {
	res, ds := compile("t$ = ti$\nprint st, ti\n")
	if HasErrors(ds) {
		t.Fatalf("errors: %v", ds)
	}
	if !strings.Contains(strings.ToLower(res.Text), "ti$") {
		t.Fatalf("TI$ lost:\n%s", res.Text)
	}
}
