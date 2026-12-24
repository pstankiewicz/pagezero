package sbasic

import (
	"strings"
	"testing"

	"pagezero/internal/syntax"
)

// The owner's example: DATA lines and a statement are packed onto one line
// up to 80 characters.
func TestPackingJoinsData(t *testing.T) {
	eqLines(t, listing(t, "data 1,2,3,6\ndata 4,5,9\nx = 1\n"), []string{"10 data 1,2,3,6:data 4,5,9:x=1"})
}

func TestPackOffKeepsEveryStatementAlone(t *testing.T) {
	text := "x = 1\n#pack off\ndata 1,2,3,6\ndata 4,5,9 ' checksum 17\n#pack on\ny = 2\nz = 3\n"
	eqLines(t, listing(t, text), []string{
		"10 x=1",
		"20 data 1,2,3,6",
		"30 data 4,5,9",
		"40 y=2:z=3",
	})
	// a source line with several statements stays one line
	eqLines(t, listing(t, "#PACK OFF\nx = 1 : y = 2\nz = 3\n"), []string{"10 x=1:y=2", "20 z=3"})
}

func TestPackOffEndsWithTheIncludedFile(t *testing.T) {
	fs := MapFS{"inc.sbas": "#pack off\ndata 1\ndata 2\n"}
	got := listing(t, "include \"inc.sbas\"\nx = 1\ny = 2\n", func(o *Options) { o.Path = "main.sbas"; o.FS = fs })
	eqLines(t, got, []string{"10 data 1", "20 data 2", "30 x=1:y=2"})
	// an included file inherits the includer's setting
	fs = MapFS{"inc.sbas": "data 1\ndata 2\n"}
	got = listing(t, "#pack off\ninclude \"inc.sbas\"\n", func(o *Options) { o.Path = "main.sbas"; o.FS = fs })
	eqLines(t, got, []string{"10 data 1", "20 data 2"})
}

func TestPackDirectiveErrors(t *testing.T) {
	for _, src := range []string{"#pack\n", "#pack maybe\n", "#pack off now\n"} {
		got := problems(src)
		if len(got) != 1 || !strings.Contains(got[0], "#pack takes on or off") {
			t.Errorf("%q: %v", src, got)
		}
	}
	if got := problems("#pack off ' one DATA per line\ndata 1\n"); len(got) != 0 {
		t.Errorf("a comment after the directive: %v", got)
	}
	// #packing is not the directive
	if isPackDirective("#packing") || !isPackDirective("#pack\ton") {
		t.Error("isPackDirective")
	}
}

func TestPackDirectiveIsHighlighted(t *testing.T) {
	toks, _ := Lexer{}.Lex([]byte("  #pack off"), 0, nil)
	if len(toks) != 1 || toks[0].Start != 2 || toks[0].End != 7 || toks[0].Kind != syntax.Keyword {
		t.Errorf("tokens %+v", toks)
	}
}

func TestPackDirectiveNoAssistFindings(t *testing.T) {
	if f := Assist([]byte("#pack off\ndata 1\n#pack on\n"), nil); len(f) != 0 {
		t.Errorf("findings %+v", f)
	}
}
