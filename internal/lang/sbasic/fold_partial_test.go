package sbasic

import (
	"strings"
	"testing"
)

func TestConstIfPartialFalseDropsBlock(t *testing.T) {
	src := "const debug = 0\nx = 1\nif debug and key$ = \"!\" then\n  print \"dbg\"\nend if\nprint x\n"
	eqLines(t, listing(t, src), []string{"10 x=1:print x"})
	src = "const debug = 0\nif key$ = \"!\" and debug then\n  print \"dbg\"\nelse\n  print \"rel\"\nend if\nprint 2\n"
	eqLines(t, listing(t, src), []string{"10 print\"rel\":print 2"})
	src = "const debug = 0\nif debug and x > 1 then print \"dbg\"\nprint 1\n"
	eqLines(t, listing(t, src), []string{"10 print 1"})
	src = "const debug = 0\nif (debug and x > 1) or (0 and y < 2) then\n  print 1\nend if\nprint 2\n"
	eqLines(t, listing(t, src), []string{"10 print 2"})
}

func TestConstIfPartialTrueKeepsThen(t *testing.T) {
	src := "const debug = 1\nif x > 1 or debug then\n  print \"a\"\nelse\n  print \"b\"\nend if\nprint 2\n"
	eqLines(t, listing(t, src), []string{"10 print\"a\":print 2"})
}

func TestConstIfPartialElseifChain(t *testing.T) {
	src := "const debug = 0\nif debug then\n  print 1\nelseif debug and k = 2 then\n  print 2\nelse\n  print 3\nend if\n"
	got := strings.Join(listing(t, src), "\n")
	if strings.Contains(got, "print 2") || !strings.Contains(got, "print 3") || strings.Contains(got, "print 1") || strings.Contains(got, "if") {
		t.Errorf("unexpected listing:\n%s", got)
	}
}

func TestConstIfPartialKeepsSideEffects(t *testing.T) {
	for _, cond := range []string{"debug and rnd(1) > 0.5", "debug and peek(56333) = 1", "debug and f(1) = 2", "x or debug and rnd(1)", "x and (debug and f(2))"} {
		src := "const debug = 0\nfunction f(n)\n  return n\nend function\nif " + cond + " then\n  print 7\nend if\n"
		got := strings.Join(listing(t, src), "\n")
		if !strings.Contains(got, "print 7") || !strings.Contains(got, "then") {
			t.Errorf("%q dropped: %s", cond, got)
		}
	}
}

func TestConstIfPartialLabelInDroppedBlock(t *testing.T) {
	src := "const debug = 0\nif debug and k = 1 then\ndbg:\n  print 1\nend if\ngoto dbg\n"
	_, ds := compile(src)
	if k := diagKeys(ds); len(k) != 1 || k[0] != "sb_label_dropped" {
		t.Errorf("diagnostics: %v", ds)
	}
}

func TestConstIfPartialParenNotWrapping(t *testing.T) {
	src := "const debug = 0\nif (debug and x) + (y) then\n  print 7\nend if\n"
	if got := strings.Join(listing(t, src), "\n"); !strings.Contains(got, "print 7") {
		t.Errorf("dropped: %s", got)
	}
}

func TestConstIfPartialOperandRange(t *testing.T) {
	// not 16-bit, or not whole: the C64 raises an error or truncates, so the test stays
	for _, cond := range []string{"x > 1 or 40000", "x > 1 and 40000 and 0", "x > 1 or 0.5", "x > 1 and 0.5", "x > 1 or -32769", "x > 1 and 0 and 40000", "x > 1 or 40000 or 1"} {
		src := "if " + cond + " then\n  print 7\nend if\n"
		if got := strings.Join(listing(t, src), "\n"); !strings.Contains(got, "then") || !strings.Contains(got, "print 7") {
			t.Errorf("%q folded: %s", cond, got)
		}
	}
	// in range: decided
	src := "if x > 1 or 32767 then\n  print 7\nend if\nprint 8\n"
	eqLines(t, listing(t, src), []string{"10 print 7:print 8"})
	src = "if x > 1 and -32768 and 0 then\n  print 7\nend if\nprint 8\n"
	eqLines(t, listing(t, src), []string{"10 print 8"})
}

// Folding is all or nothing and does not depend on the operand order: the
// whole condition must be error-free, so the result is the same wherever the
// deciding constant stands.
func TestConstIfPartialIsOrderIndependent(t *testing.T) {
	pairs := [][2]string{
		{"x > 1 and 0 and 40000", "x > 1 and 40000 and 0"},
		{"x > 1 or 1 or 40000", "x > 1 or 40000 or 1"},
		{"0 and 40000 and x > 1", "40000 and 0 and x > 1"},
	}
	for _, p := range pairs {
		for _, cond := range p {
			src := "if " + cond + " then\n  print 7\nend if\nprint 8\n"
			if got := strings.Join(listing(t, src), "\n"); !strings.Contains(got, "then") || !strings.Contains(got, "print 7") {
				t.Errorf("%q folded: %s", cond, got)
			}
		}
	}
}

// A dropped operand that can raise a C64 error keeps the test: a bare
// variable (it may hold 40000: ?ILLEGAL QUANTITY), a string (?TYPE MISMATCH),
// an array, arithmetic (?OVERFLOW, ?DIVISION BY ZERO), SQR of a negative.
func TestConstIfPartialKeepsErrors(t *testing.T) {
	for _, cond := range []string{
		"x or 1", "x$ or 1", "0 and x", "0 and x$", "0 and a(1) > 1", "0 and x / y > 1", "0 and x * y > 1",
		"0 and sqr(x) > 1", "0 and len(a$) > 1", "0 and x$ = 5", "0 and x + 1 > 1", "1 or left$(a$, 1) = \"a\"",
	} {
		src := "dim a(3)\nif " + cond + " then\n  print 7\nend if\n"
		if got := strings.Join(listing(t, src), "\n"); !strings.Contains(got, "then") || !strings.Contains(got, "print 7") {
			t.Errorf("%q folded: %s", cond, got)
		}
	}
}

// ABS, SGN and INT take every number, so they do not stop the fold. The
// lexer gives the word and the parenthesis as two tokens.
func TestConstIfPartialPureFunctions(t *testing.T) {
	for _, cond := range []string{"0 and abs(x) > 1", "0 and sgn(x) = 1", "0 and int(abs(x)) = 1", "0 and ti > 60", "0 and st = 64", "0 and x$ = \"a\""} {
		src := "if " + cond + " then\n  print 7\nend if\nprint 8\n"
		eqLines(t, listing(t, src), []string{"10 print 8"})
	}
	src := "if 1 or int(abs(x)) > 3 then\n  print 7\nend if\nprint 8\n"
	eqLines(t, listing(t, src), []string{"10 print 7:print 8"})
}
