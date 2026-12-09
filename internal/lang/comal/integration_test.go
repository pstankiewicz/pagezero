package comal_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/fold"
	"pagezero/internal/helpref"
	"pagezero/internal/lang"
	"pagezero/internal/lang/comal"
	"pagezero/internal/project"
	"pagezero/internal/symidx"
)

type lines []string

func (l lines) Lines() int { return len(l) }
func (l lines) Line(i int, dst []byte) []byte {
	return append(dst[:0], l[i]...)
}

func TestLexerGolden(t *testing.T) {
	names := [...]string{"plain", "keyword", "opcode", "directive", "label", "number", "string", "control", "comment", "operator", "lineno", "data", "error"}
	cases := []struct{ line, want string }{
		{`PRINT "hi" // x`, `PRINT:directive "hi":string // x:comment`},
		{`0010 FOR i:=1 TO 3.5 DO`, `0010:lineno FOR:keyword 1:number TO:keyword 3.5:number DO:keyword`},
		{`IF a$ IN b$ AND x THEN`, `IF:keyword IN:operator AND:operator THEN:keyword`},
		{`PRINT "open`, `PRINT:directive "open:error`},
		{`PRINT "a""b"`, `PRINT:directive "a""b":string`},
		{`USE turtle; forward(10)`, `USE:directive forward:directive 10:number`},
		{`start'graphics`, ``},
	}
	for _, c := range cases {
		toks, _ := comal.Lexer{}.Lex([]byte(c.line), 0, nil)
		var parts []string
		for _, tk := range toks {
			parts = append(parts, fmt.Sprintf("%s:%s", c.line[tk.Start:tk.End], names[tk.Kind]))
		}
		if got := strings.Join(parts, " "); got != c.want {
			t.Errorf("%q\n got %s\nwant %s", c.line, got, c.want)
		}
	}
}

func TestFoldBlocks(t *testing.T) {
	src := lines{
		"PROC a",
		"  IF x THEN",
		"    PRINT 1",
		"  ELSE",
		"    PRINT 2",
		"  ENDIF",
		"  IF y THEN PRINT 3",
		"ENDPROC a",
		"PROC b EXTERNAL \"b\"",
		"FOR i:=1 TO 2 DO NULL",
		"100 WHILE z DO // c",
		"110   NULL",
		"120 ENDWHILE",
	}
	got := map[fold.Region]bool{}
	for _, r := range fold.Regions(src, fold.RulesFor("comal")) {
		got[r] = true
	}
	for _, w := range []fold.Region{{Start: 0, End: 6}, {Start: 1, End: 2}, {Start: 3, End: 4}, {Start: 10, End: 11}} {
		if !got[w] {
			t.Errorf("missing %v in %v", w, got)
		}
	}
}

func TestLanguageAndSymbols(t *testing.T) {
	if lang.ForPath("a.CML").ID != "comal" {
		t.Error("language")
	}
	in := symidx.Scan("x.cml", []byte("PROC polygon(sides, len) CLOSED\nENDPROC polygon\nFUNC sq(x)\n  RETURN x*x\nENDFUNC sq\n"))
	if in == nil || len(in.Syms) != 2 || in.Syms[0].Name != "polygon" || in.Syms[0].Detail != "(sides, len)" || in.Syms[1].Name != "sq" {
		t.Errorf("%+v", in)
	}
}

func TestHelpPages(t *testing.T) {
	for _, w := range []string{"proc", "ENDIF", "forward", "volume", "enter", "use", "key$", "chr$"} {
		for _, l := range []string{"en", "pl"} {
			d, ok := helpref.ComalWord(l, w)
			if !ok || d.Markdown == "" {
				t.Errorf("%s/%s: no page", w, l)
			}
		}
	}
	for _, k := range helpref.Keys("comal") {
		en, _ := helpref.ComalWord("en", k)
		pl, _ := helpref.ComalWord("pl", k)
		if en.Markdown == pl.Markdown {
			t.Errorf("%s: Polish equals English", k)
		}
	}
	// every word of the structure group has a page
	for _, w := range comal.All() {
		if w.Group == comal.GroupStructure {
			if _, ok := helpref.ComalWord("en", w.Name); !ok {
				t.Errorf("structure word %s has no page", w.Name)
			}
		}
	}
}

func TestProjectValidation(t *testing.T) {
	dir := t.TempDir()
	write := func(toml string) error {
		if err := os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := project.Load(dir)
		return err
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"comal\"\nsources=[\"m.cml\"]\n"); err != nil {
		t.Errorf("valid: %v", err)
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"comal\"\nsources=[\"m.cml\"]\noutput=\"build/a.prg\"\n"); err == nil {
		t.Error("a .prg output accepted")
	}
	if err := write("name=\"a\"\nmachine=\"vic20\"\n[[targets]]\nlanguage=\"comal\"\nsources=[\"m.cml\"]\n"); err == nil {
		t.Error("comal on a VIC-20 accepted")
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"comal\"\nsources=[\"m.cml\"]\nstart=\"go\"\n"); err == nil {
		t.Error("start on a comal target accepted")
	}
}
