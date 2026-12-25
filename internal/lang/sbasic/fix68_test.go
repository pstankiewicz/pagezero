package sbasic

import (
	"strings"
	"testing"
)

func joined(t *testing.T, src string) string {
	t.Helper()
	return strings.Join(listing(t, src), "\n")
}

func TestConstIfStringsComparedAsPetscii(t *testing.T) {
	// the C64 puts capitals ($C1..) above lower case ($41..): "a" < "B" is true
	// (ASCII says false), "Ab" < "aB" is false (ASCII says true)
	if got := joined(t, "const a$ = \"a\"\nif a$ < \"B\" then print \"r1\"\n"); got != `10 print"r1"` {
		t.Errorf("const a$ < B: %s", got)
	}
	if got := joined(t, "if \"a\" < \"B\" then\n print \"r1\"\nend if\nprint 2\n"); got != `10 print"r1":print 2` {
		t.Errorf("a < B: %s", got)
	}
	if got := joined(t, "if \"Ab\" < \"aB\" then\n print \"r1\"\nend if\nprint 2\n"); got != `10 print 2` {
		t.Errorf("Ab < aB: %s", got)
	}
	// a control code makes the order unknown here: the test stays for run time
	if got := joined(t, "if \"{red}\" < \"a\" then\n print \"r1\"\nend if\n"); !strings.Contains(got, "if") {
		t.Errorf("{red}: %s", got)
	}
	// \ and | are the same PETSCII byte: equal, so the branch runs
	if got := joined(t, "if \"\\\" = \"|\" then\n print \"r1\"\nend if\n"); got != `10 print"r1"` {
		t.Errorf("backslash and bar: %s", got)
	}
	// ordering that holds in PETSCII still folds
	if got := joined(t, "if \"a\" < \"b\" then\n print \"r1\"\nend if\n"); got != `10 print"r1"` {
		t.Errorf("plain order: %s", got)
	}
	if got := joined(t, "if \"{red}\" = \"{red}\" then\n print \"r1\"\nend if\n"); got != `10 print"r1"` {
		t.Errorf("identical: %s", got)
	}
}

func TestConstIfFractionsStayAtRunTime(t *testing.T) {
	for _, cond := range []string{"0.1+0.2 = 0.3", "0.7+0.1 = 0.8", "not -1.5", "1e10+1 = 1e10", "1/3 = 0.5"} {
		got := joined(t, "if "+cond+" then\n print \"r1\"\nend if\nprint 2\n")
		if !strings.Contains(got, "if") {
			t.Errorf("%s was folded: %s", cond, got)
		}
	}
	if got := joined(t, "const half = -0.5\nif half and 1 then\n print \"r1\"\nend if\n"); !strings.Contains(got, "if") {
		t.Errorf("fractional const was folded: %s", got)
	}
	// out of the 16-bit range for AND: not folded
	if got := joined(t, "if 40000 and 1 then\n print \"r1\"\nend if\n"); !strings.Contains(got, "if") {
		t.Errorf("out of range: %s", got)
	}
	// whole numbers still fold
	if got := joined(t, "if 2+3 = 5 and not 0 then\n print \"r1\"\nend if\n"); got != `10 print"r1"` {
		t.Errorf("whole numbers: %s", got)
	}
}

func TestConstIfDroppedDataIsKept(t *testing.T) {
	src := "const d = 0\nif d then\n data 1,2\nend if\ndata 3\nread a\nprint a\n"
	got := joined(t, src)
	if !strings.Contains(got, "data 1,2") || strings.Index(got, "data 1,2") > strings.Index(got, "data 3") {
		t.Errorf("block: %s", got)
	}
	got = joined(t, "const d = 0\nif d then print: data 7\ndata 3\nread a\n")
	if !strings.Contains(got, "data 7") || strings.Contains(got, "print") {
		t.Errorf("one line: %s", got)
	}
	got = joined(t, "const d = 1\nif d then\n print 1\nelse\n data 5\nend if\n")
	if !strings.Contains(got, "data 5") {
		t.Errorf("else branch: %s", got)
	}
}

func TestConstIfThenLineNumber(t *testing.T) {
	for _, src := range []string{"if 1 then 100\nprint 1\n", "if 0 then 100\nprint 1\n", "x = 1\nif x then 100\n"} {
		got := diagAt(src, Options{Path: "m.sbas"})
		if len(got) == 0 || !strings.HasSuffix(got[0], "sb_no_numbers") {
			t.Errorf("%q: %v", src, got)
		}
	}
}

func TestRestoreLabelBeforeSubKeepsItsLine(t *testing.T) {
	src := "restore tbl\nread a\nprint a\nend\ntbl:\nsub foo\n data 5\nend sub\ndata 9\n"
	got := listing(t, src)
	txt := strings.Join(got, "\n")
	// the label's line is the jump-over GOTO, not a place behind the routine
	if !strings.Contains(txt, "goto") {
		t.Errorf("no jump-over line for the RESTORE label: %s", txt)
	}
}

func TestFoldKeepsListRange(t *testing.T) {
	if got := joined(t, "list 10-20\n"); got != "10 list 10-20" {
		t.Errorf("list: %s", got)
	}
	if got := joined(t, "x = 1\nif x then list 10-20\n"); !strings.Contains(got, "list 10-20") {
		t.Errorf("list after then: %s", got)
	}
}

func TestJumpOverStaysAfterStop(t *testing.T) {
	got := joined(t, "stop\nsub foo\n print 1\nend sub\nprint 2\n")
	if !strings.Contains(got, "goto") {
		t.Errorf("jump-over after STOP is gone: %s", got)
	}
	got = joined(t, "end\nsub foo\n print 1\nend sub\nprint 2\n")
	if strings.Contains(got, "goto") {
		t.Errorf("jump-over after END should not be emitted: %s", got)
	}
}

func TestConstExprMessageNamesCause(t *testing.T) {
	for src, want := range map[string]string{
		"const a = x + 1\n":         "sb_const_expr_var",
		"const a = 2 ^ 3\n":         "sb_const_expr_pow",
		"const a = 1 / 3\n":         "sb_const_expr_div",
		"const a = 1 / 0\n":         "sb_const_expr_div",
		"const a = 0.5 + 1\n":       "sb_const_expr_frac",
		"const a = 99999 * 99999\n": "sb_const_expr_range",
		"const a = peek(1)\n":       "sb_const_expr",
	} {
		got := diagAt(src, Options{Path: "m.sbas"})
		if len(got) == 0 || !strings.HasSuffix(got[0], want) {
			t.Errorf("%q: %v, want %s", src, got, want)
		}
	}
}
