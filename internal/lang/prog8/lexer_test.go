package prog8

import (
	"strings"
	"testing"

	"pagezero/internal/syntax"
	"pagezero/internal/syntax/syntaxtest"
)

func TestLexer(t *testing.T) {
	cases := []struct{ in, want string }{
		{`%import textio`, `dir[%import]`},
		{`%zeropage basicsafe`, `dir[%zeropage]`},
		{`    sub start() {`, `kw[sub] opr[(] opr[)] opr[{]`},
		{`    ubyte x = $ff + %1010_0101 + 0x1F + 0b11 + 1_000`, `kw[ubyte] opr[=] num[$ff] opr[+] num[%1010_0101] opr[+] num[0x1F] opr[+] num[0b11] opr[+] num[1_000]`},
		{`    float f = 3.14e-3 ; why`, `kw[float] opr[=] num[3.14e-3] rem[; why]`},
		{`    txt.print("a;b\"c") ; c`, `opr[.] opr[(] str["a;b\"c"] opr[)] rem[; c]`},
		{`    c = 'x'`, `opr[=] str['x']`},
		{`    if_cs goto label`, `kw[if_cs] kw[goto]`},
		{`    ubyte @zp counter`, `kw[ubyte] dir[@zp]`},
		{`label:`, `lbl[label:]`},
		{`    x = a ? 1 : 2`, `opr[=] opr[?] num[1] opr[:] num[2]`},
		{`    s = "open`, `opr[=] err["open]`},
		{`    $`, `opr[$]`},
		{`    %`, `opr[%]`},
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

func TestInlineAsm(t *testing.T) {
	lines := []string{
		`    %asm {{`,
		`        lda #$00   ; clear`,
		`loop:   dex`,
		`    }} x = 1`,
		`    y = 2`,
	}
	want := []string{
		`dir[%asm] opr[{{]`,
		`op[lda] opr[#] num[$00] rem[; clear]`,
		`lbl[loop:] op[dex]`,
		`opr[}}] opr[=] num[1]`,
		`opr[=] num[2]`,
	}
	wantState := []syntax.State{stateAsm, stateAsm, stateAsm, stateCode, stateCode}
	st := syntax.State(0)
	for i, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		if got := syntaxtest.Render(l, toks); got != want[i] {
			t.Errorf("line %d %q:\n got %s\nwant %s", i, l, got, want[i])
		}
		if st != wantState[i] {
			t.Errorf("line %d: state %d, want %d", i, st, wantState[i])
		}
	}
	// One-line form.
	toks, st := Lexer{}.Lex([]byte(`%asm {{ nop }}`), 0, nil)
	if st != stateCode || syntaxtest.Render(`%asm {{ nop }}`, toks) != `dir[%asm] opr[{{] op[nop] opr[}}]` {
		t.Errorf("one-line asm: %s state %d", syntaxtest.Render(`%asm {{ nop }}`, toks), st)
	}
}

func FuzzLexer(f *testing.F) {
	f.Add(`%asm {{ lda #1 }} "x`, uint32(0))
	f.Add(`}} ;`, uint32(1))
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
