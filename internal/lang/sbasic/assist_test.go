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
		if line, ok := want[f.Key]; !ok || f.Line != line || f.Col != 0 || f.End != 0 || len(f.Fixes) != 0 {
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
