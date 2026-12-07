package search

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestTranslateVim(t *testing.T) {
	for _, tc := range []struct {
		pat, expr string
	}{
		{`foo`, `foo`},
		{`a.c`, `a.c`},
		{`a*`, `a*`},
		{`*a`, `\*a`},
		{`^*`, `^\*`},
		{`a\+`, `a+`},
		{`a\=`, `a?`},
		{`a\?`, `a?`},
		{`a+?`, `a\+\?`},
		{`\(ab\)\|cd`, `(ab)|cd`},
		{`(x)|y`, `\(x\)\|y`},
		{`a\{2,3}`, `a{2,3}`},
		{`a\{-}`, `a*?`},
		{`a\{-1,}`, `a{1,}?`},
		{`a\{,4}`, `a{0,4}`},
		{`a\{3}`, `a{3}`},
		{`a\{2,3\}`, `a{2,3}`},
		{`\<lda\>`, `\blda\b`},
		{`\s\+$`, `[ \t]+$`},
		{`\d\d`, `[0-9][0-9]`},
		{`\S`, `[^ \t\n]`},
		{`[abc]`, `[abc]`},
		{`[^abc]`, `[^abc\n]`},
		{`\_[abc]`, `[abc\n]`},
		{`[a\-z]`, `[a\-z]`},
		{`[[:alpha:]]x`, `[[:alpha:]]x`},
		{`[abc`, `\[abc`},
		{`a$b`, `a\$b`},
		{`a^b`, `a\^b`},
		{`x\|^y`, `x|^y`},
		{`x$\|y`, `x$|y`},
		{`\v(a|b)+`, `(a|b)+`},
		{`\v<foo>`, `\bfoo\b`},
		{`\va{2}`, `a{2}`},
		{`\Ma*`, `a\*`},
		{`\Ma\*`, `a*`},
		{`\Va.b`, `a\.b`},
		{`\Va\.b`, `a.b`},
		{`\%(a\|b\)`, `(?:a|b)`},
		{`\%^x`, `\Ax`},
		{`\%x41`, `\x{41}`},
		{`\%d65`, `\x{41}`},
		{`\%u20ac`, `\x{20ac}`},
		{`\_.`, `(?s:.)`},
		{`\_s`, `[ \t\n]`},
		{`a\nb`, `a\nb`},
		{`\t`, `\t`},
		{`$d020`, `\$d020`},
		{`#\$ff`, `#\$ff`},
		{`ż`, `ż`},
	} {
		vp, err := TranslateVim(tc.pat, "")
		if err != nil {
			t.Errorf("%q: %v", tc.pat, err)
			continue
		}
		if vp.Expr != tc.expr {
			t.Errorf("%q: got %q, want %q", tc.pat, vp.Expr, tc.expr)
		}
	}
}

func TestTranslateVimLastSub(t *testing.T) {
	vp, err := TranslateVim(`x~y`, "a.b")
	if err != nil || vp.Expr != `xa\.by` {
		t.Fatalf("got %q, %v", vp.Expr, err)
	}
}

func TestTranslateVimCase(t *testing.T) {
	vp, _ := TranslateVim(`\cFoo`, "")
	if vp.Case != VimCaseIgnore || !vp.Upper {
		t.Errorf("\\c: %+v", vp)
	}
	vp, _ = TranslateVim(`foo\C`, "")
	if vp.Case != VimCaseMatch || vp.Upper {
		t.Errorf("\\C: %+v", vp)
	}
	vp, _ = TranslateVim(`\S`, "")
	if vp.Upper {
		t.Error("an escaped capital counted for smartcase")
	}
}

func TestTranslateVimZs(t *testing.T) {
	vp, err := TranslateVim(`\(f\)oo\zsbar\ze\(z\)`, "")
	if err != nil {
		t.Fatal(err)
	}
	if vp.Expr != `(f)oo(bar)(z)` || vp.Group != 2 || len(vp.Groups) != 3 || vp.Groups[1] != 1 || vp.Groups[2] != 3 {
		t.Fatalf("%+v", vp)
	}
	m, err := Compile(vp.Expr, Options{Regex: true, Case: true})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("xx foobarz")
	var got []int
	m.Each(data, 0, len(data), func(loc []int) bool { got = loc; return false })
	if got == nil || string(data[got[2*vp.Group]:got[2*vp.Group+1]]) != "bar" {
		t.Fatalf("loc %v", got)
	}
}

func TestTranslateVimErrors(t *testing.T) {
	for _, tc := range []struct {
		pat  string
		kind VimErrorKind
		item string
	}{
		{`\(a\)\1`, VimBackref, `\1`},
		{`foo\(bar\)\@=`, VimLookaround, `\@=`},
		{`\(foo\)\@<!x`, VimLookaround, `\@<!`},
		{`\(a`, VimUnmatched, `\(`},
		{`a\)`, VimUnmatched, `\)`},
		{`a\&b`, VimUnsupported, `\&`},
		{`\%[abc]`, VimUnsupported, `\%[`},
		{`\%23l`, VimUnsupported, `\%23l`},
		{`a\zsb\|c`, VimUnsupported, `\zs`},
		{`\z(a\)`, VimUnsupported, `\z(`},
		{`\{2}`, VimInvalid, ``},
		{`a\{x}`, VimInvalid, ``},
		{strings.Repeat("a", MaxPattern+1), VimTooLong, ``},
	} {
		_, err := TranslateVim(tc.pat, "")
		var ve *VimError
		if !errors.As(err, &ve) {
			t.Errorf("%q: error %v", tc.pat, err)
			continue
		}
		if ve.Kind != tc.kind || tc.item != "" && ve.Item != tc.item {
			t.Errorf("%q: got %v %q, want %v %q", tc.pat, ve.Kind, ve.Item, tc.kind, tc.item)
		}
		if ve.Error() == "" {
			t.Error("empty message")
		}
	}
}

func TestEachEmptyMatches(t *testing.T) {
	m, err := Compile("^", Options{Regex: true})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("a\nb\nc")
	var starts []int
	m.Each(data, 1, len(data)+1, func(loc []int) bool { starts = append(starts, loc[0]); return true })
	if len(starts) != 2 || starts[0] != 2 || starts[1] != 4 {
		t.Fatalf("starts %v", starts)
	}
}

func TestEachManyMatches(t *testing.T) {
	m, _ := Compile("a", Options{Regex: true})
	data := []byte(strings.Repeat("a", 5000))
	n := 0
	m.Each(data, 10, 4000, func(loc []int) bool { n++; return true })
	if n != 3990 {
		t.Fatalf("n = %d", n)
	}
}

func TestTranslateVimLinear(t *testing.T) {
	pat := strings.Repeat(`\(`, 400) + strings.Repeat(`[`, 200)
	t0 := time.Now()
	_, _ = TranslateVim(pat, "")
	if d := time.Since(t0); d > time.Second*speedFactor {
		t.Fatalf("took %v", d)
	}
}

func FuzzTranslateVim(f *testing.F) {
	for _, s := range []string{`foo`, `\v(a|b){2,}`, `\(a\)\zsb\ze`, `[^\]x]`, `\%x41\_s*`, `a\{-1,3}`, `\M.*\V$`, `~`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, pat string) {
		vp, err := TranslateVim(pat, "x")
		if err != nil || vp.Expr == "" {
			return
		}
		m, err := Compile(vp.Expr, Options{Regex: true})
		if err != nil {
			t.Fatalf("%q -> %q: %v", pat, vp.Expr, err)
		}
		data := []byte("abc\nfoo bar\n$d020\n")
		m.Each(data, 0, len(data)+1, func(loc []int) bool {
			if vp.Group > 0 && len(loc) <= 2*vp.Group+1 {
				t.Fatalf("%q: group %d missing", pat, vp.Group)
			}
			for _, g := range vp.Groups {
				if len(loc) <= 2*g+1 {
					t.Fatalf("%q: group %d missing", pat, g)
				}
			}
			return true
		})
	})
}
