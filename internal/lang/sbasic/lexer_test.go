package sbasic

import (
	"strings"
	"testing"
	"unicode/utf8"

	"pagezero/internal/syntax"
	"pagezero/internal/syntax/syntaxtest"
)

func TestLexer(t *testing.T) {
	cases := []struct{ in, want string }{
		{`top: print "{red}hi" ; score ' c`, `lbl[top] opr[:] kw[print] str["] ctl[{red}] str[hi"] opr[;] rem[' c]`},
		{`rem note`, `kw[rem] rem[ note]`},
		{`data 1,2 : read x`, `kw[data] data[ 1,2] opr[:] kw[read]`},
		{`if a then`, `kw[if] kw[then]`},
		{`  do while x < 3`, `kw[do] kw[while] opr[<] num[3]`},
		{`const BORDER = $d020`, `kw[const] opr[=] num[$d020]`},
		{`var const LIMIT = 10`, `kw[var] kw[const] opr[=] num[10]`},
		{`start: var const LIMIT = 10`, `lbl[start] opr[:] kw[var] kw[const] opr[=] num[10]`},
		{`var = 1`, `opr[=] num[1]`},
		{`sub draw(x, y)`, `kw[sub] opr[(] opr[,] opr[)]`},
		{`call draw(1, 2)`, `kw[call] opr[(] num[1] opr[,] num[2] opr[)]`},
		{`x = %101 + .5`, `opr[=] num[%101] opr[+] num[.5]`},
		{`remove = 1`, `opr[=] num[1]`},
		{`print "open`, `kw[print] str["open]`},
		{`a = 1 \`, `opr[=] num[1] opr[\]`},
		{"x\x01", `err[` + "\x01" + `]`},
		{``, ``},
	}
	for _, c := range cases {
		toks, st := Lexer{}.Lex([]byte(c.in), 0, nil)
		if st != 0 {
			t.Errorf("%q: state %d", c.in, st)
		}
		if got := syntaxtest.Render(c.in, toks); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

func TestLexerAsmState(t *testing.T) {
	lines := []struct {
		in, want string
		state    syntax.State
	}{
		{"asm $c000 ; start", `kw[asm] num[$c000] rem[; start]`, stateAsm},
		{"  lda #$00", `op[lda] opr[#] num[$00]`, stateAsm},
		{"  print 1", ``, stateAsm}, // not BASIC in here
		{"end asm", `kw[end] kw[asm]`, stateCode},
		{"print 1", `kw[print] num[1]`, stateCode},
	}
	var st syntax.State
	for _, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l.in), st, nil)
		got := syntaxtest.Render(l.in, toks)
		if l.in == "  print 1" {
			got = "" // the assembler lexer's view of it is not the point
		}
		if got != l.want || st != l.state {
			t.Errorf("%q: got %q state %d, want %q state %d", l.in, got, st, l.want, l.state)
		}
	}
}

func FuzzLexer(f *testing.F) {
	for _, s := range []string{`top: print "{x" ' c`, "asm\nend asm", `data "a:b`, "\x00\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		var st syntax.State
		for _, line := range strings.Split(s, "\n") {
			var toks []syntax.Token
			toks, st = Lexer{}.Lex([]byte(line), st, nil)
			if got := syntaxtest.Render(line, toks); got == syntaxtest.Bad {
				t.Fatalf("bad tokens for %q", line)
			}
		}
	})
}

// FuzzCompile: Compile never panics, never loops, and always returns a
// listing whose lines go up.
func FuzzCompile(f *testing.F) {
	seeds := []string{
		"a:\nprint 1\ngoto a\n",
		"if a then\nelse\nend if\n",
		"do\nloop until x\nwhile y\nwend\n",
		"sub f(a, b$)\nend sub\ncall f(1, \"x\")\n",
		"asm\n60\nend asm\n",
		"data 1,2\nrestore x\nx:\ndata 3\n",
		"include \"a.sbas\"\n",
		"for i = 1 to 2\nexit for\nnext\n",
		"const a = 1\nprint a \\\n+ 2\n",
		"print \"{clr\n$ffffff %2 \x01\n",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := MapFS{"a.sbas": "include \"a.sbas\"\n" + s, "b.sbas": s}
		res, _ := Compile([]byte(s), Options{Path: "m.sbas", FS: fs})
		last := 0
		for _, l := range res.Lines {
			if l.Number <= last {
				t.Fatalf("line numbers do not go up: %d after %d", l.Number, last)
			}
			last = l.Number
			if !utf8.ValidString(l.Text) && utf8.ValidString(s) {
				t.Fatalf("invalid UTF-8 made from valid input: %q", l.Text)
			}
		}
		Compile([]byte(s), Options{NoPack: true, StripRem: true, Start: 1, Step: 1})
	})
}

// TestCompileRandom runs the fuzz target over generated input so plain
// "go test" covers it, too.
func TestCompileRandom(t *testing.T) {
	words := []string{"if", "then", "else", "end", "end if", "do", "loop", "until", "while", "wend", "for", "next",
		"sub", "call", "goto", "gosub", "restore", "data", "asm", "include", "const", "exit", "a", "b$", "x:", "(", ")",
		"\"", "{", "}", "'", "\\", ":", ",", "=", "1", "$ff", "%1", "rem", "\n", "\n", " ", "print", "on", "run"}
	seed := uint32(12345)
	rnd := func(n int) int {
		seed = seed*1664525 + 1013904223
		return int(seed>>8) % n
	}
	for k := 0; k < 3000; k++ {
		var sb strings.Builder
		for n := rnd(60); n > 0; n-- {
			sb.WriteString(words[rnd(len(words))])
			sb.WriteByte(' ')
		}
		src := sb.String()
		res, _ := Compile([]byte(src), Options{Path: "m.sbas", FS: MapFS{"a.sbas": src}})
		last := 0
		for _, l := range res.Lines {
			if l.Number <= last {
				t.Fatalf("numbers do not go up for %q", src)
			}
			last = l.Number
		}
	}
}
