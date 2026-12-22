package forth

import (
	"strings"
	"testing"

	"pagezero/internal/syntax"
	"pagezero/internal/syntax/syntaxtest"
)

func TestLexerGolden(t *testing.T) {
	cases := []struct{ in, want string }{
		{`: flash ( -- ) begin 1 $d020 +! again ;`, `kw[:] lbl[flash] rem[( -- )] kw[begin] num[1] num[$d020] dir[+!] kw[again] kw[;]`},
		{`\ a comment : x`, `rem[\ a comment : x]`},
		{`.( Hello, world! )`, `dir[.(] str[Hello, world! )]`},
		{`: foo ." bar" ;`, `kw[:] lbl[foo] dir[."] str[bar"] kw[;]`},
		{`s" text`, `dir[s"] err[text]`},
		{`hex ff 10 decimal 10 ff`, `dir[hex] num[ff] num[10] dir[decimal] num[10]`},
		{`16 base ! ff`, `num[16] dir[base] dir[!] num[ff]`},
		{`#10 %101 $-1f 'a' 70000`, `num[#10] num[%101] num[$-1f] num['a']`},
		{`include main`, `dir[include] str[main]`},
		{`code x $d020 inc, rts, end-code`, `kw[code] lbl[x] num[$d020] op[inc,] op[rts,] kw[end-code]`},
		{`char a emit`, `dir[char] num[a] dir[emit]`},
		{`variable v`, `kw[variable] lbl[v]`},
	}
	for _, c := range cases {
		toks, _ := Lexer{}.Lex([]byte(c.in), 0, nil)
		got := syntaxtest.Render(c.in, toks)
		want := c.want
		if got != want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, want)
		}
	}
}

func TestMultiLineComment(t *testing.T) {
	lines := []string{"( one", "two )", "dup"}
	want := []string{`rem[( one]`, `rem[two )]`, `dir[dup]`}
	st := syntax.State(0)
	for i, l := range lines {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		if got := syntaxtest.Render(l, toks); got != want[i] {
			t.Errorf("line %d: got %s want %s", i, got, want[i])
		}
	}
}

func finds(src string) []string {
	var out []string
	for _, f := range Check([]byte(src)) {
		out = append(out, f.Key+":"+itoa(f.Line+1))
	}
	return out
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestCheckValid(t *testing.T) {
	ok := []string{
		": a 1 if 2 else 3 then ;",
		": a 10 0 do i . loop ;",
		": a begin 1 until ; : b begin 1 while 2 repeat ; : c begin again ;",
		": t case 1 of .\" one\" endof 2 of endof endcase ;",
		"( multi\nline ) : x 1 ;",
		"variable v 5 constant c : x v @ c + ;",
		"code f $d020 inc, rts, end-code",
		": endif postpone then ; immediate",
		"include lib\n\\ done",
	}
	for _, s := range ok {
		if f := finds(s); len(f) != 0 {
			t.Errorf("%q: %v", s, f)
		}
	}
}

func TestCheckInvalid(t *testing.T) {
	cases := []struct{ src, want string }{
		{": a 1", "fth_unclosed:1"},
		{": a 1 if 2 ;", "fth_unclosed:1"},
		{"then", "fth_unexpected:1"},
		{": a 1 if 2 loop then ;", "fth_unexpected:1"},
		{"1 if", "fth_outside:1"},
		{": a if else else then ;", "fth_else_twice:1"},
		{": a begin ;", "fth_unclosed:1"},
		{": a 1 do ;", "fth_unclosed:1"},
		{";", "fth_unexpected:1"},
		{": a : b ;", "fth_nested:1"},
		{"( open", "fth_comment:1"},
		{`." open`, "fth_string:1"},
		{": a undefinedword ;", "fth_unknown:1"},
		{": a a ;", "fth_self:1"},
		{": a case 1 of endcase ;", "fth_mismatch:1"},
	}
	for _, c := range cases {
		found := false
		for _, f := range finds(c.src) {
			if f == c.want {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: %v, want %s", c.src, finds(c.src), c.want)
		}
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	src := "\\ Hello\r\n: Foo ( n -- ) dup . ;\n"
	enc, bad := Encode([]byte(src))
	if bad != 0 || enc[0] != 1 || enc[1] != 8 {
		t.Fatalf("bad=%d head=% x", bad, enc[:2])
	}
	if enc[2] != 0x5C || enc[len(enc)-1] != 0x0D {
		t.Errorf("% x", enc)
	}
	// lower case letters are $41-$5A, upper case $C1-$DA
	if enc[4] != 0xC8 || enc[5] != 0x45 {
		t.Errorf("Hello: % x", enc[3:9])
	}
	got := string(Decode(enc))
	if want := "\\ Hello\n: Foo ( n -- ) dup . ;\n"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
	enc, bad = Encode([]byte("a\tb \u00a3 \u00e9"))
	if bad != 1 || string(Decode(enc)) != "a b \\ ?\n" {
		t.Errorf("bad=%d %q", bad, Decode(enc))
	}
}

func TestDefinitions(t *testing.T) {
	defs, inc := Definitions([]byte("include lib\n: sq ( n -- n ) dup * ;\nvariable cnt\ncode f rts, end-code\n"))
	if len(inc) != 1 || inc[0] != "lib" {
		t.Errorf("includes %v", inc)
	}
	var got []string
	for _, d := range defs {
		got = append(got, d.Kind+":"+d.Name+d.Detail)
	}
	want := "word:sq( n -- n ) var:cnt word:f"
	if strings.Join(got, " ") != want {
		t.Errorf("got %v", got)
	}
}

func TestWords(t *testing.T) {
	for _, n := range []string{"dup", "lda,#", "sta,(y)", "(jmp),", "play-mml"} {
		if !Known(n) {
			t.Errorf("%s unknown", n)
		}
	}
	if Known("lda,") != true || Known("sta,#") {
		t.Error("mnemonic forms")
	}
}

func FuzzScan(f *testing.F) {
	f.Add(": a ( b ) .\" c ;", uint32(0))
	f.Fuzz(func(t *testing.T, s string, st uint32) {
		if strings.ContainsRune(s, '\n') {
			return
		}
		toks, _ := ScanLine([]byte(s), State(st), nil)
		if syntaxtest.Render(s, func() []syntax.Token {
			var o []syntax.Token
			for _, k := range toks {
				o = append(o, syntax.Token{Start: k.Start, End: k.End})
			}
			return o
		}()) == syntaxtest.Bad {
			t.Fatal("bad tokens")
		}
	})
}

func TestLongParenCommentClosesAfterCut(t *testing.T) {
	line := []byte("( " + strings.Repeat("x ", 3000) + ") dup")
	toks, st := ScanLine(line, 0, nil)
	if st != 0 {
		t.Fatalf("state %d after a comment closed past the cut", st)
	}
	if len(toks) == 0 || toks[0].Kind != KComment || toks[0].Open || toks[0].End != len(line)-4 {
		t.Fatalf("tokens %v", toks)
	}
	open := []byte("( " + strings.Repeat("x ", 3000))
	if _, st = ScanLine(open, 0, nil); st == 0 {
		t.Fatal("an open comment must keep the state")
	}
}
