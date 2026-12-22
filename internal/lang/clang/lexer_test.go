package clang

import (
	"strings"
	"testing"

	"pagezero/internal/syntax"
	"pagezero/internal/syntax/syntaxtest"
)

func TestLexer(t *testing.T) {
	cases := []struct{ in, want string }{
		{`#include <stdio.h>`, `dir[#include] str[<stdio.h>]`},
		{`#include "my.h"`, `dir[#include] str["my.h"]`},
		{`  #  pragma  optimize (on)`, `dir[#  pragma] opr[(] opr[)]`},
		{`#define MAX 0x10 // size`, `dir[#define] num[0x10] rem[// size]`},
		{`int main(void) {`, `kw[int] opr[(] kw[void] opr[)] opr[{]`},
		{`static __fastcall__ void f(void);`, `kw[static] kw[__fastcall__] kw[void] opr[(] kw[void] opr[)] opr[;]`},
		{`char c = '\n'; /* x */`, `kw[char] opr[=] str['] esc[\n] str['] opr[;] rem[/* x */]`},
		{`s = "a\x41\101\"b";`, `opr[=] str["a] esc[\x41] esc[\101] esc[\"] str[b"] opr[;]`},
		{`s = L"w";`, `opr[=] str[L"w"] opr[;]`},
		{`x = 0x1F + 0b101 + 017 + 1.5e-3f + 10UL + 0x1.8p-3 + 0x1e+2;`, `opr[=] num[0x1F] opr[+] num[0b101] opr[+] num[017] opr[+] num[1.5e-3f] opr[+] num[10UL] opr[+] num[0x1.8p-3] opr[+] num[0x1e] opr[+] num[2] opr[;]`},
		{`x = .5 + 1'000;`, `opr[=] num[.5] opr[+] num[1'000] opr[;]`},
		{`s = "open`, `opr[=] err["open]`},
		{`// comment \ with slash`, `rem[// comment \ with slash]`},
		{`a->b = c;`, `opr[-] opr[>] opr[=] opr[;]`},
		{`p = &x;  `, `opr[=] opr[&] opr[;]`},
	}
	for _, c := range cases {
		toks, st := Lexer{}.Lex([]byte(c.in), 0, nil)
		if st != 0 {
			t.Errorf("%q: state %d", c.in, st)
		}
		got := render(c.in, toks)
		if got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

// render is syntaxtest.Render with the escapes written as esc[...] and the
// plain identifiers left out.
func render(line string, toks []syntax.Token) string {
	s := syntaxtest.Render(line, toks)
	return strings.ReplaceAll(s, "ctl[", "esc[")
}

func TestComments(t *testing.T) {
	lines := []string{`int a; /* start`, `   middle #define x`, `end */ int b; /* again */ int c;`}
	want := []string{`kw[int] opr[;] rem[/* start]`, `rem[   middle #define x]`, `rem[end */] kw[int] opr[;] rem[/* again */] kw[int] opr[;]`}
	wantState := []syntax.State{stateComment, stateComment, stateCode}
	st := syntax.State(0)
	for i, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		if got := render(l, toks); got != want[i] {
			t.Errorf("line %d:\n got %s\nwant %s", i, got, want[i])
		}
		if st != wantState[i] {
			t.Errorf("line %d: state %d, want %d", i, st, wantState[i])
		}
	}
}

func TestPreprocessorContinuation(t *testing.T) {
	lines := []string{`#define ADD(a, b) \`, `   ((a) + 1) \`, `   + (b)`, `#x`, `int y;`}
	wantState := []syntax.State{stateCont, stateCont, stateCode, stateCode, stateCode}
	st := syntax.State(0)
	for i, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		if st != wantState[i] {
			t.Errorf("line %d: state %d, want %d", i, st, wantState[i])
		}
		if i == 1 {
			for _, tk := range toks {
				if tk.Kind == syntax.Directive {
					t.Errorf("a # inside a continuation is a directive: %v", tk)
				}
			}
		}
	}
	// A backslash at the end of a plain line does not continue anything.
	if _, st := (Lexer{}).Lex([]byte(`int a = 1; \`), 0, nil); st != stateCode {
		t.Errorf("state %d", st)
	}
	// Windows line ends.
	if _, st := (Lexer{}).Lex([]byte("#define A \\\r"), 0, nil); st != stateCont {
		t.Errorf("CRLF: state %d", st)
	}
}

func TestLinear(t *testing.T) {
	long := strings.Repeat(`"a\`, 20000) + strings.Repeat("0x1e+", 20000) + strings.Repeat("/*", 20000)
	toks, _ := Lexer{}.Lex([]byte(long), 0, nil)
	if syntaxtest.Render(long, toks) == syntaxtest.Bad {
		t.Fatal("bad tokens")
	}
}

func FuzzLexer(f *testing.F) {
	f.Add(`#include <a.h> "x\q' /* L"y" 0x1p+ \`, uint32(0))
	f.Add(`end */ #define`, uint32(1))
	f.Add(`'\x`, uint32(3))
	f.Fuzz(func(t *testing.T, s string, st uint32) {
		if strings.ContainsRune(s, '\n') {
			return
		}
		toks, _ := Lexer{}.Lex([]byte(s), syntax.State(st%8), nil)
		if syntaxtest.Render(s, toks) == syntaxtest.Bad {
			t.Fatalf("bad tokens for %q", s)
		}
	})
}

// A // comment that ends in a backslash goes on with the next line (audit 53,
// A53-P2).
func TestLineCommentContinues(t *testing.T) {
	lines := []string{`// see c:\dir\`, `int hidden = 1;`, `int shown;`}
	want := []string{`rem[// see c:\dir\]`, `rem[int hidden = 1;]`, `kw[int] opr[;]`}
	st := syntax.State(0)
	for i, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		if got := render(l, toks); got != want[i] {
			t.Errorf("line %d:\n got %s\nwant %s", i, got, want[i])
		}
	}
	if st != stateCode {
		t.Errorf("final state %d", st)
	}
}

// A directive after a block comment on the same line is still a directive.
func TestDirectiveAfterComment(t *testing.T) {
	line := `/* c */ #define X 1`
	toks, _ := Lexer{}.Lex([]byte(line), 0, nil)
	if got, want := render(line, toks), `rem[/* c */] dir[#define] num[1]`; got != want {
		t.Errorf("got %s want %s", got, want)
	}
	line = `end */ #define X 1`
	toks, _ = Lexer{}.Lex([]byte(line), stateComment, nil)
	if got, want := render(line, toks), `rem[end */] dir[#define] num[1]`; got != want {
		t.Errorf("got %s want %s", got, want)
	}
}
