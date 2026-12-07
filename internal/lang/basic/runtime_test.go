package basic

import (
	"strings"
	"testing"
)

func TestExplainBadSubscript(t *testing.T) {
	src := "10 i=15\n20 a(i)=1\n30 end\n"
	x := ExplainError([]byte(src), nil, RuntimeError{Err: 18, Text: "?BAD SUBSCRIPT ERROR", Line: 20,
		Vars: []RuntimeVar{{Name: "I", Text: " 15", Num: 15, IsNum: true}}})
	if x.Line != 1 || x.Severity != Error || x.Code != CodeRuntime {
		t.Fatalf("finding = %+v", x.Finding)
	}
	want := "?BAD SUBSCRIPT ERROR IN 20: array A has 11 elements (0 to 10), the index was 15"
	if x.Message != want {
		t.Fatalf("message = %q, want %q", x.Message, want)
	}
	if x.Why == "" || x.Help != "dim" {
		t.Fatalf("why %q help %q", x.Why, x.Help)
	}
	if len(x.Fixes) == 0 || x.Fixes[0].Key != "fix_add_dim" {
		t.Fatalf("fixes = %+v", x.Fixes)
	}
	got := applyFix(src, x.Fixes[0])
	if !strings.HasPrefix(got, "10 dim a(15):i=15\n") {
		t.Fatalf("fixed = %q", got)
	}
	if strings.Join(x.Vars, ";") != "I = 15" {
		t.Fatalf("vars = %q", x.Vars)
	}
}

func TestExplainBadSubscriptGrowsDim(t *testing.T) {
	src := "10 dim a(5)\n20 for i=0 to 8:a(i)=1:next\n"
	x := ExplainError([]byte(src), nil, RuntimeError{Err: 18, Text: "?BAD SUBSCRIPT ERROR", Line: 20,
		Vars: []RuntimeVar{
			{Name: "A", Array: true, Dims: []int{6}},
			{Name: "I", Text: " 6", Num: 6, IsNum: true},
		}})
	if !strings.Contains(x.Message, "array A has 6 elements (0 to 5), the index was 6") {
		t.Fatalf("message = %q", x.Message)
	}
	if len(x.Fixes) == 0 || x.Fixes[0].Key != "fix_grow_dim" {
		t.Fatalf("fixes = %+v", x.Fixes)
	}
	if got := applyFix(src, x.Fixes[0]); !strings.HasPrefix(got, "10 dim a(6)\n") {
		t.Fatalf("fixed = %q", got)
	}
	if !strings.Contains(strings.Join(x.Vars, ";"), "DIM A(5)") {
		t.Fatalf("vars = %q", x.Vars)
	}
}

func TestExplainDivisionByZero(t *testing.T) {
	src := "10 a=1/b\n"
	x := ExplainError([]byte(src), nil, RuntimeError{Err: 20, Text: "?DIVISION BY ZERO ERROR", Line: 10})
	if x.Message != "?DIVISION BY ZERO ERROR IN 10: B is 0 here" {
		t.Fatalf("message = %q", x.Message)
	}
	if strings.Join(x.Vars, ";") != "A = 0;B = 0" {
		t.Fatalf("vars = %q", x.Vars)
	}
}

func TestExplainReturnWithoutGosub(t *testing.T) {
	src := "10 gosub 100\n20 print \"x\"\n100 print \"s\"\n110 return\n"
	x := ExplainError([]byte(src), nil, RuntimeError{Err: 12, Text: "?RETURN WITHOUT GOSUB ERROR", Line: 110})
	if x.Message != "?RETURN WITHOUT GOSUB ERROR IN 110" {
		t.Fatalf("message = %q", x.Message)
	}
	var found bool
	for _, f := range x.Fixes {
		if f.Key == "fix_insert_end" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no END fix in %+v", x.Fixes)
	}
}

func TestExplainEndAndBreak(t *testing.T) {
	src := "10 print 1\n20 end\n"
	x := ExplainError([]byte(src), nil, RuntimeError{End: true, Line: 20})
	if x.Severity != Info || x.Line != 1 || x.Message != "the program ended with END in line 20" {
		t.Fatalf("end = %+v", x.Finding)
	}
	x = ExplainError([]byte(src), nil, RuntimeError{Break: true, Line: 10})
	if x.Severity != Info || x.Line != 0 || len(x.Fixes) != 0 {
		t.Fatalf("break = %+v", x.Finding)
	}
}

func TestExplainUnknownLineAndError(t *testing.T) {
	x := ExplainError([]byte("10 print\n"), nil, RuntimeError{Err: 29, Text: "?LOAD ERROR", Line: 500})
	if x.Line != -1 || x.WhyKey != "bas_rt_why_other" || x.Message != "?LOAD ERROR IN 500" {
		t.Fatalf("finding = %+v", x.Finding)
	}
	x = ExplainError(nil, nil, RuntimeError{Err: 18, Text: "?BAD SUBSCRIPT ERROR", Line: 10})
	if x.Line != -1 || len(x.Fixes) != 0 {
		t.Fatalf("empty source = %+v", x.Finding)
	}
}
