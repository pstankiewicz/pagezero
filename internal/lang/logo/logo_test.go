package logo

import (
	"strings"
	"testing"

	"pagezero/internal/syntax"
)

const sample = "; square\nTO SQUARE :SIZE\n  REPEAT 4 [FD :SIZE RT 90] ; four sides\nEND\n\nDRAW\nSQUARE 50\n"

func TestLexerGolden(t *testing.T) {
	type tk struct {
		text string
		kind syntax.Kind
	}
	var got []tk
	var st syntax.State
	for _, l := range strings.Split(sample, "\n") {
		var toks []syntax.Token
		toks, st = Lexer{}.Lex([]byte(l), st, nil)
		for _, x := range toks {
			got = append(got, tk{l[x.Start:x.End], x.Kind})
		}
	}
	want := []tk{
		{"; square", syntax.Comment},
		{"TO", syntax.Keyword}, {"SQUARE", syntax.Label}, {":SIZE", syntax.Data},
		{"REPEAT", syntax.Directive}, {"4", syntax.Number}, {"FD", syntax.Directive}, {":SIZE", syntax.Data},
		{"RT", syntax.Directive}, {"90", syntax.Number}, {"; four sides", syntax.Comment},
		{"END", syntax.Keyword},
		{"DRAW", syntax.Directive},
		{"50", syntax.Number},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %v want %v", i, got[i], want[i])
		}
	}
}

func TestDefinitions(t *testing.T) {
	d := Definitions([]byte(sample + "MAKE \"X 5\n"))
	if len(d) != 2 || d[0].Name != "SQUARE" || d[0].Detail != ":SIZE" || d[0].Line != 1 || d[0].End != 3 || d[1].Name != "X" || d[1].Kind != "var" {
		t.Errorf("%+v", d)
	}
}

func keys(fs []Finding) string {
	var s []string
	for _, f := range fs {
		s = append(s, f.Key)
	}
	return strings.Join(s, ",")
}

func TestCheck(t *testing.T) {
	if f := Check([]byte(sample)); len(f) != 0 {
		t.Errorf("clean sample: %v", keys(f))
	}
	cases := []struct{ src, want string }{
		{"TO A\nFD 1\nTO B\nEND\n", "lgo_no_end"},
		{"TO A\nFD 1\n", "lgo_no_end"},
		{"END\n", "lgo_end_alone"},
		{"REPEAT 4 [FD 1\n", "lgo_bracket_open"},
		{"FD 1]\n", "lgo_bracket_close"},
		{"FRED 1\n", "lgo_unknown"},
		{"PRINT [HELLO WORLD]\n", ""},
		{"REPEAT 2 [PRINT [A B] BOGUS]\n", "lgo_unknown"},
	}
	for _, c := range cases {
		if got := keys(Check([]byte(c.src))); got != c.want {
			t.Errorf("%q: got %q want %q", c.src, got, c.want)
		}
	}
}

func TestEncode(t *testing.T) {
	// The bytes of a file Logo's own SAVE wrote (measured with a real
	// Language Disk): $00 $20, then upper case PETSCII text, $0D per line.
	got, bad := Encode([]byte("to square :s\r\n  repeat 4 [fd :s rt 90]\n\u00e9"))
	want := []byte{0x00, 0x20}
	want = append(want, "TO SQUARE :S\r  REPEAT 4 [FD :S RT 90]\r?\r"...)
	if string(got) != string(want) || bad != 1 {
		t.Errorf("% x bad %d", got, bad)
	}
}

func TestPrimitives(t *testing.T) {
	for _, n := range []string{"fd", "forward", "pu", "setshape", "tell", "repeat", "to"[:0] + "make", "po"} {
		if !Known(n) {
			t.Errorf("%s unknown", n)
		}
	}
	if Known("fred") {
		t.Error("fred")
	}
}
