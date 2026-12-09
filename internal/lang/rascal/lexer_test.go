package rascal

import (
	"testing"

	"pagezero/internal/syntax"
	"pagezero/internal/syntax/syntaxtest"
)

func TestLexerGolden(t *testing.T) {
	lines := []string{
		`program Hello; // main`,
		`var x : Byte = $1F + %101;`,
		`  PrintString("hi \" there", 0, 0);`,
		`asm("`,
		`   lda #$00 ; not a comment for us`,
		`");`,
		`/* a`,
		`   b */ y := 'a' + 1.5;`,
		`@use "unit/cart"`,
		`  s := Screen::width;`,
	}
	want := []string{
		`kw[program] opr[;] rem[// main]`,
		`kw[var] opr[:] kw[Byte] opr[=] num[$1F] opr[+] num[%101] opr[;]`,
		`opr[(] str["hi \" there"] opr[,] num[0] opr[,] num[0] opr[)] opr[;]`,
		`kw[asm] opr[(] str["]`,
		`str[   lda #$00 ; not a comment for us]`,
		`str["] opr[)] opr[;]`,
		`rem[/*] rem[ a]`,
		`rem[   b */] opr[:] opr[=] str['a'] opr[+] num[1.5] opr[;]`,
		`dir[@use] str["unit/cart"]`,
		`opr[:] opr[=] opr[:] opr[:] opr[;]`,
	}
	st := syntax.State(0)
	for i, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		got := syntaxtest.Render(l, toks)
		if got != want[i] {
			t.Errorf("line %d %q:\n got %s\nwant %s", i, l, got, want[i])
		}
	}
	if st != stateCode {
		t.Errorf("final state %d", st)
	}
}

func TestScanTokens(t *testing.T) {
	src := "@use \"a\"\r\nprogram X;\r\nbegin x := 1; end.\n"
	toks, errs := Scan([]byte(src))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if !toks[0].Arg || !toks[1].Arg || toks[2].Arg {
		t.Fatalf("directive args: %+v", toks[:3])
	}
	if toks[2].Line != 1 || toks[2].Col != 0 || !toks[2].First {
		t.Fatalf("token 2: %+v", toks[2])
	}
}
