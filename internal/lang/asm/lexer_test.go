package asm

import (
	"strings"
	"testing"

	"pagezero/internal/syntax"
	"pagezero/internal/syntax/syntaxtest"
)

func TestLexer(t *testing.T) {
	cases := []struct{ in, want string }{
		{`start   lda #$00      ; clear`, `lbl[start] op[lda] opr[#] num[$00] rem[; clear]`},
		{`        sta $d020`, `op[sta] num[$d020]`},
		{`loop:   dex`, `lbl[loop:] op[dex]`},
		{`        !byte %0101, %..##..##, 'a', "txt"`, `dir[!byte] num[%0101] opr[,] num[%..##..##] opr[,] str['a'] opr[,] str["txt"]`},
		{`        .word 0x1234, 42`, `dir[.word] num[0x1234] opr[,] num[42]`},
		{`#import "lib.asm"`, `dir[#import] str["lib.asm"]`},
		{`        lda.w $0002,x // KickAss`, `op[lda.w] num[$0002] opr[,] rem[// KickAss]`},
		{`        lda #<label`, `op[lda] opr[#] opr[<]`},
		{`+       inx`, `lbl[+] op[inx]`},
		{`        LDA ($FB),Y`, `op[LDA] opr[(] num[$FB] opr[)] opr[,]`},
		{`nop`, `op[nop]`},
		{`        lda "unterminated`, `op[lda] err["unterminated]`},
		{`        lda #'a`, `op[lda] opr[#] str['a]`},
		{`        jmp *`, `op[jmp] opr[*]`},
		{`        lda #"\""`, `op[lda] opr[#] str["\""]`},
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

func TestBlockComment(t *testing.T) {
	lines := []string{"  lda #1 /* start", "still comment", "end */ rts", "/*/ x */"}
	want := []string{
		"op[lda] opr[#] num[1] rem[/*] rem[ start]",
		"rem[still comment]",
		"rem[end */] op[rts]",
		"rem[/*] rem[/ x */]",
	}
	st := syntax.State(0)
	for i, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		if got := syntaxtest.Render(l, toks); got != want[i] {
			t.Errorf("line %d %q:\n got %s\nwant %s", i, l, got, want[i])
		}
	}
	if st != 0 {
		t.Errorf("final state %d", st)
	}
}

func FuzzLexer(f *testing.F) {
	f.Add(`x lda #$ff ; c`, uint32(0))
	f.Add(`*/ "a\"`, uint32(1))
	f.Fuzz(func(t *testing.T, s string, st uint32) {
		if strings.ContainsRune(s, '\n') {
			return
		}
		toks, _ := Lexer{}.Lex([]byte(s), syntax.State(st%2), nil)
		if syntaxtest.Render(s, toks) == syntaxtest.Bad {
			t.Fatalf("bad tokens for %q", s)
		}
	})
}

func BenchmarkLexer(b *testing.B) {
	line := []byte(`loop    lda table,x     ; fetch the next colour`)
	b.SetBytes(int64(len(line)))
	for b.Loop() {
		Lexer{}.Lex(line, 0, nil)
	}
}
