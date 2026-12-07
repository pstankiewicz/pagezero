package basic

import (
	"strings"
	"testing"

	"pagezero/internal/syntax/syntaxtest"
)

func TestLexer(t *testing.T) {
	cases := []struct{ in, want string }{
		{`10 print "hello"`, `ln[10] kw[print] str["hello"]`},
		{`20 goto 10`, `ln[20] kw[goto] num[10]`},
		{`30 rem anything: print`, `ln[30] kw[rem] rem[ anything: print]`},
		{`40 data 1,2,"a:b",3:print`, `ln[40] kw[data] data[ 1,2,] str["a:b"] data[,3] opr[:] kw[print]`},
		{`50 print "{clr}{red}hi"`, `ln[50] kw[print] str["] ctl[{clr}] ctl[{red}] str[hi"]`},
		{`60 a$="x":b%=1.5e-3`, `ln[60] opr[=] str["x"] opr[:] opr[=] num[1.5e-3]`},
		// The ROM finds FOR inside FORTUNE; the colours must show it.
		{`70 fortune=1`, `ln[70] kw[for] opr[=] num[1]`},
		{`80 input#1,a`, `ln[80] kw[input#] num[1] opr[,]`},
		{`90 PRINT CHR$(147)`, `ln[90] kw[PRINT] kw[CHR$] opr[(] num[147] opr[)]`},
		{`100 print "unterminated`, `ln[100] kw[print] str["unterminated]`},
		{`110 if a>b then 10`, `ln[110] kw[if] opr[>] kw[then] num[10]`},
		{`120 x=.5`, `ln[120] opr[=] num[.5]`},
		{``, ``},
		{`   `, ``},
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

func TestMatchKeywordOrder(t *testing.T) {
	for in, want := range map[string]byte{
		"input#1": 0x84, "input a": 0x85, "print#": 0x98, "print": 0x99,
		"goto": 0x89, "go to": 0xcb, "tab(": 0xa3, "STR$(": 0xc4,
	} {
		k, ok := MatchKeyword([]byte(in))
		if !ok || k.Token != want {
			t.Errorf("MatchKeyword(%q) = %#x %v, want %#x", in, k.Token, ok, want)
		}
	}
	if _, ok := MatchKeyword([]byte("xyz")); ok {
		t.Error("xyz matched")
	}
	if len(Keywords) != 0xcb-0x80+1 {
		t.Errorf("%d keywords", len(Keywords))
	}
	for i, k := range Keywords {
		if int(k.Token) != 0x80+i {
			t.Errorf("keyword %q has token %#x at index %d", k.Text, k.Token, i)
		}
	}
}

func BenchmarkLexer(b *testing.B) {
	line := []byte(`1000 print "{clr}score:";sc:if sc>hi then hi=sc:gosub 2000:rem new high`)
	b.SetBytes(int64(len(line)))
	for b.Loop() {
		Lexer{}.Lex(line, 0, nil)
	}
}

func FuzzLexer(f *testing.F) {
	f.Add(`10 print "a{x}b":rem c`)
	f.Add(`20 data 1,"2`)
	f.Fuzz(func(t *testing.T, s string) {
		if strings.ContainsRune(s, '\n') {
			return
		}
		toks, _ := Lexer{}.Lex([]byte(s), 0, nil)
		if syntaxtest.Render(s, toks) == syntaxtest.Bad {
			t.Fatalf("bad tokens for %q", s)
		}
	})
}
