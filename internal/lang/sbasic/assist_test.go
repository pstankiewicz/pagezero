package sbasic

import (
	"testing"

	"pagezero/internal/lang/basic"
)

func TestAssistMapsToTheSource(t *testing.T) {
	src := "rem structured\nprint \"hi\"\n\npoke 1024,300\nx = 5/0\nif x then\n  a(20) = 1\nend if\n"
	got := Assist([]byte(src), nil)
	want := map[string]int{"bas_byte": 3, "bas_div_zero": 4, "bas_array_no_dim": 6}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for _, f := range got {
		if line, ok := want[f.Key]; !ok || f.Line != line || f.Col != 0 || f.End != 0 {
			t.Errorf("%v key %s fixes %d", f.Diagnostic, f.Key, len(f.Fixes))
		}
	}
}

func TestAssistLeavesFlowToTheCompiler(t *testing.T) {
	// the loops and jumps the compiler makes are its own
	src := "do\n  print 1\nloop\nprint 2\n"
	for _, f := range Assist([]byte(src), nil) {
		if f.Code == basic.CodeUnreachable || f.Code == basic.CodeFallInto {
			t.Errorf("%v", f.Diagnostic)
		}
	}
	if got := Assist([]byte("if x then\n"), nil); got != nil {
		t.Errorf("a program with errors: %v", got)
	}
}

func TestAssistFixesInTheSource(t *testing.T) {
	src := "#dialect v2\nscore = 1\npoke 1024,300\nlongname$ = 5\nif score then\n  table(20) = 1\nend if\n"
	want := map[string]string{
		"fix_low_byte": "#dialect v2\nscore = 1\npoke 1024,44\nlongname$ = 5\nif score then\n  table(20) = 1\nend if\n",
		"fix_wrap":     "#dialect v2\nscore = 1\npoke 1024,300\nlongname$ = str$(5)\nif score then\n  table(20) = 1\nend if\n",
		"fix_add_dim":  "#dialect v2\ndim table(20)\nscore = 1\npoke 1024,300\nlongname$ = 5\nif score then\n  table(20) = 1\nend if\n",
	}
	seen := map[string]bool{}
	for _, f := range Assist([]byte(src), nil) {
		for _, fx := range f.Fixes {
			e := fx.Edits[0]
			got := src[:e.Start] + e.Text + src[e.End:]
			if got != want[fx.Key] {
				t.Errorf("%s: got %q", fx.Key, got)
			}
			seen[fx.Key] = true
		}
	}
	for k := range want {
		if !seen[k] {
			t.Errorf("no fix %s", k)
		}
	}
	// a value written twice in the line is not guessed at
	for _, f := range Assist([]byte("poke 300,300\n"), nil) {
		if len(f.Fixes) != 0 {
			t.Errorf("%v", f.Fixes)
		}
	}
}

func TestAssistResultNamesTheFile(t *testing.T) {
	r, _ := Compile([]byte("poke 1,300\n"), Options{Path: "dir/a.sbas"})
	got := AssistResult(&r)
	if len(got) != 1 || got[0].File != "dir/a.sbas" || got[0].Line != 0 || got[0].Fixes != nil {
		t.Fatalf("%+v", got)
	}
}
