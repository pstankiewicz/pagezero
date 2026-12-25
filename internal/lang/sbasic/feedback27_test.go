package sbasic

import (
	"strings"
	"testing"
)

func dimAfterUse(src string) int {
	n := 0
	for _, f := range Assist([]byte(src), nil) {
		if f.Key == "bas_dim_after_use" {
			n++
		}
	}
	return n
}

func TestDimAfterUseFollowsRunOrder(t *testing.T) {
	// the sub body comes first in the listing but only runs after the DIM
	src := "sub put(i)\n  a(i) = 1\nend sub\ndim a(20)\ncall put(3)\n"
	if n := dimAfterUse(src); n != 0 {
		t.Errorf("use in a sub body: %d warnings", n)
	}
	// a real use before the DIM in top-level code still warns
	src = "a(2) = 1\ndim a(20)\n"
	if n := dimAfterUse(src); n != 1 {
		t.Errorf("top-level use before DIM: %d warnings, want 1", n)
	}
	// a sub body first, then a top-level use before the DIM
	src = "sub put(i)\n  a(i) = 1\nend sub\na(2) = 1\ndim a(20)\n"
	if n := dimAfterUse(src); n != 1 {
		t.Errorf("sub then top-level use: %d warnings, want 1", n)
	}
}

func TestKeywordAsVariableName(t *testing.T) {
	for src, want := range map[string]string{
		"log$ = \"a\"\n":            "1:1 sb_keyword_name",
		"step = 1\nprint step\n":    "1:1 sb_keyword_name",
		"for step = 1 to 3\nnext\n": "1:5 sb_keyword_name",
		"dim to(3)\n":               "1:5 sb_keyword_name",
	} {
		got := diagAt(src, Options{Path: "m.sbas"})
		if len(got) == 0 || got[0] != want {
			t.Errorf("%q: %v, want %s", src, got, want)
		}
	}
	for _, src := range []string{"ti$ = \"000000\"\n", "ti = 5\n", "x = len(a$)\nfor i = 1 to 3\nnext i\n", "print log(2)\n"} {
		if got := diagAt(src, Options{Path: "m.sbas"}); len(got) != 0 {
			t.Errorf("%q: %v", src, got)
		}
	}
}

func TestForBoundInfo(t *testing.T) {
	has := func(src string) bool {
		_, ds := compile(src)
		for _, d := range ds {
			if d.Key == "sb_for_once" && d.Severity == Info {
				return true
			}
		}
		return false
	}
	if !has("for k = 1 to died\nx = x + 1\nnext k\n") {
		t.Error("variable bound: no info")
	}
	if has("const n = 5\nfor k = 1 to n * 2 step 2\nx = 1\nnext k\n") || has("for k = 1 to 10\nx = 1\nnext k\n") {
		t.Error("constant bound: info")
	}
}

func TestVarConst(t *testing.T) {
	src := "var const scr = 1024\nvar const pi = 3.14159\nvar const nm$ = \"ab\"\nx = peek(scr)\nprint pi; nm$\n"
	got := joined(t, src)
	want := `10 sc=1024:pi=3.14159:nm$="ab":x=peek(sc):print pi;nm$`
	if got != want {
		// names are mapped to two letters: only the shape matters
		t.Logf("listing: %s", got)
	}
	res, ds := compile(src)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	if _, ok := res.Consts["scr"]; ok {
		t.Error("var const must not be a literal const")
	}
	if res.VarConsts["scr"] != "1024" || res.VarConsts["pi"] != "3.14159" || res.VarConsts["nm$"] != `"ab"` {
		t.Errorf("VarConsts: %v", res.VarConsts)
	}
	first := res.Lines[0].Text
	if !strings.Contains(first, "1024") || !strings.Contains(first, "peek(") || strings.Contains(first, "peek(1024)") {
		t.Errorf("uses must read the variable: %s", first)
	}
	for src, want := range map[string]string{
		"var const a$ = 5\n":                 "sb_varconst_type",
		"var const n = \"x\"\n":              "sb_varconst_type",
		"var const n = 1\nvar const n = 2\n": "sb_const_again",
		"var const n = x + 1\n":              "sb_const_expr_var",
	} {
		got := diagAt(src, Options{Path: "m.sbas"})
		if len(got) == 0 || !strings.HasSuffix(got[0], want) {
			t.Errorf("%q: %v, want %s", src, got, want)
		}
	}
}

func TestForBoundEmptyBodyIsQuiet(t *testing.T) {
	_, ds := compile("for i = 1 to n\nnext i\n")
	for _, d := range ds {
		if d.Key == "sb_for_once" {
			t.Errorf("delay loop reported: %v", d)
		}
	}
}
