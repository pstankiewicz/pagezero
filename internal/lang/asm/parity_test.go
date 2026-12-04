package asm

// Cases ported from test_tokens_for_colours of tests/c64_asm/test_parse.py of
// the c64_asm plugin of C64 Studio for Untitled 3000 (MIT License, Copyright
// (c) 2026 Marcin Staniszczak and contributors). The plugin's classes are
// mnemonic, number, string, comment and directive; PageZero's lexer also
// marks punctuation (opr), which the plugin leaves uncoloured.

import (
	"testing"
	"time"

	"pagezero/internal/syntax/syntaxtest"
)

func TestParityTokensForColours(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`        lda #$00      ; black`, `op[lda] opr[#] num[$00] rem[; black]`},
		{`        !byte 1,2,"hi;"`, `dir[!byte] num[1] opr[,] num[2] opr[,] str["hi;"]`},
		{`        .text "x;y" // KickAss comment`, `dir[.text] str["x;y"] rem[// KickAss comment]`},
		{`        BasicUpstart2(start)`, `dir[BasicUpstart2] opr[(] opr[)]`},
		// the plugin colours * in "*=$0801" as a directive; PageZero treats it as an operator
		{`*=$0801`, `opr[*] opr[=] num[$0801]`},
	} {
		toks, st := Lexer{}.Lex([]byte(c.in), 0, nil)
		if st != 0 {
			t.Errorf("%q: state %d", c.in, st)
		}
		got := syntaxtest.Render(c.in, toks)
		if c.want == "" {
			t.Logf("%q -> %s", c.in, got) // recorded in docs/parity.md
			continue
		}
		if got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

// test_long_runs_of_spaces_parse_in_linear_time, for the lexer
func TestParityLexerLongRunsOfSpaces(t *testing.T) {
	const n = 200000
	sp := make([]byte, n)
	for i := range sp {
		sp[i] = ' '
	}
	start := time.Now()
	for _, line := range []string{"A =" + string(sp) + "x" + string(sp), "* =" + string(sp), "A" + string(sp), string(sp) + "="} {
		Lexer{}.Lex([]byte(line), 0, nil)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %s", d)
	}
}
