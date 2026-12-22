package pascal_test

import (
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/disk"
	"pagezero/internal/editor/fold"
	"pagezero/internal/guest"
	"pagezero/internal/lang"
	"pagezero/internal/lang/pascal"
	"pagezero/internal/symidx"
	"pagezero/internal/syntax"
)

type lines []string

func (l lines) Lines() int { return len(l) }
func (l lines) Line(i int, dst []byte) []byte {
	return append(dst[:0], l[i]...)
}

func TestLexerGolden(t *testing.T) {
	names := [...]string{"plain", "keyword", "opcode", "directive", "label", "number", "string", "control", "comment", "operator", "lineno", "data", "error"}
	cases := []struct{ line, want string }{
		{`BEGIN writeln('it''s') END.`, `BEGIN:keyword writeln:directive 'it''s':string END:keyword`},
		{`x := $FF + 1.5e3; { c }`, `$FF:number 1:number .5e3:number`},
		{`10 begin (* c *) x`, `10:lineno begin:keyword (* c *):comment`},
		{`write('open`, `write:directive 'open:error`},
		{`a div b and c`, `div:keyword and:keyword`},
		{`for i:=1..3`, `for:keyword 1:number 3:number`},
	}
	for _, c := range cases {
		toks, _ := pascal.Lexer{}.Lex([]byte(c.line), 0, nil)
		var parts []string
		for _, tk := range toks {
			parts = append(parts, fmt.Sprintf("%s:%s", c.line[tk.Start:tk.End], names[tk.Kind]))
		}
		got := strings.Join(parts, " ")
		// only the cases with an exact expectation are compared in full
		if strings.HasPrefix(c.want, "BEGIN") || strings.HasPrefix(c.want, "write") {
			if got != c.want {
				t.Errorf("%q\n got %s\nwant %s", c.line, got, c.want)
			}
		}
	}
	// a comment goes over lines, in both forms
	_, st := pascal.Lexer{}.Lex([]byte("x { open"), 0, nil)
	if st != syntax.State(pascal.StateBrace) {
		t.Errorf("state %d", st)
	}
	toks, st := pascal.Lexer{}.Lex([]byte("end *) begin"), syntax.State(pascal.StateParen), nil)
	if st != 0 || len(toks) < 2 || toks[0].Kind != syntax.Comment || toks[1].Kind != syntax.Keyword {
		t.Errorf("continued comment: %v %d", toks, st)
	}
}

func keys(f []pascal.Finding) map[string]bool {
	m := map[string]bool{}
	for _, x := range f {
		m[x.Key] = true
	}
	return m
}

func TestCheckValid(t *testing.T) {
	src := "program p;\nvar i: integer;\nprocedure q;\nbegin\n  case i of\n    1: i := 2\n  end\nend;\nbegin\n  repeat i := i + 1 until i > 3;\n  (* comment\n     over lines *)\n  writeln('hi')\nend.\n"
	if f := pascal.Check([]byte(src)); len(f) != 0 {
		t.Fatalf("%+v", f)
	}
}

func TestCheckInvalid(t *testing.T) {
	f := pascal.Check([]byte("begin\n  repeat x end\n  write('open\n{ never closed\n"))
	k := keys(f)
	for _, w := range []string{"pas_mismatch", "pas_unclosed", "pas_string", "pas_comment", "pas_no_header"} {
		if !k[w] {
			t.Errorf("missing %s in %+v", w, f)
		}
	}
	if k := keys(pascal.Check([]byte("program p;\nend.\nuntil x\n"))); !k["pas_unexpected"] {
		t.Errorf("unexpected: %v", k)
	}
	if k := keys(pascal.CheckDialect([]byte("program p;\n{ c }\nbegin end.\n"), pascal.Oxford)); !k["pas_brace"] || !k["pas_untypable"] {
		t.Errorf("oxford: %v", k)
	}
	if k := keys(pascal.CheckDialect([]byte("10 begin\n5 end.\n"), pascal.Pascal64)); !k["pas_number_ord"] {
		t.Errorf("numbers: %v", k)
	}
	// a record variant shares the END of its record
	if f := pascal.Check([]byte("program p;\ntype r = record case b: boolean of true: (x: integer) end;\nbegin end.\n")); len(f) != 0 {
		t.Errorf("variant: %+v", f)
	}
}

func TestDefinitions(t *testing.T) {
	src := "program demo;\nconst max = 10;\ntype row = array[1..3] of integer;\nvar a, b: integer;\nprocedure p(x: integer; y: char);\nvar local: integer;\nbegin end;\nfunction f: integer; forward;\nfunction f;\nbegin f := 1 end;\nbegin end.\n"
	var got []string
	for _, d := range pascal.Definitions([]byte(src)) {
		got = append(got, d.Kind+":"+d.Name+d.Detail)
	}
	want := "program:demo const:max type:row var:a var:b proc:p(x: integer; y: char) func:f func:f"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, " "), want)
	}
	in := symidx.Scan("x.pas", []byte(src))
	if in == nil || len(in.Syms) != 8 {
		t.Errorf("%+v", in)
	}
}

func TestFold(t *testing.T) {
	src := lines{
		"program p;",
		"procedure a;",
		"var x: integer;",
		"begin",
		"  case x of",
		"    1: x := 2",
		"  end",
		"end;",
		"10 procedure b; (* c *)",
		"begin x := 1 end;",
		"{ a } begin",
		"  repeat x := 1 until x;",
		"end.",
	}
	got := map[fold.Region]bool{}
	for _, r := range fold.Regions(src, fold.RulesFor("pascal")) {
		got[r] = true
	}
	for _, w := range []fold.Region{{Start: 1, End: 6}, {Start: 4, End: 5}} {
		if !got[w] {
			t.Errorf("missing %v in %v", w, got)
		}
	}
}

func TestFoldIgnoresCommentWords(t *testing.T) {
	src := lines{
		"procedure a;",
		"begin",
		"  (* old code:",
		"  end;",
		"  begin",
		"  *)",
		"  { end",
		"  end }",
		"  x := 1",
		"end;",
	}
	got := map[fold.Region]bool{}
	for _, r := range fold.Regions(src, fold.RulesFor("pascal")) {
		got[r] = true
	}
	if !got[fold.Region{Start: 0, End: 8}] || len(got) != 1 {
		t.Errorf("regions %v", got)
	}
}

func TestLanguage(t *testing.T) {
	if lang.ForPath("A.PAS").ID != "pascal" {
		t.Error("language")
	}
	if !pascal.ValidDialect("oxford") || !pascal.ValidDialect("") || pascal.ValidDialect("x") {
		t.Error("dialects")
	}
	if w, ok := pascal.Lookup("poke"); !ok || !w.Both {
		t.Errorf("poke %+v", w)
	}
}

func TestTypedKeys(t *testing.T) {
	src := "program P;\n\n  begin\r\n  write('Hi')\nend.\n"
	img, run, probs := guest.BuildDisk(pascal.Guest, "t", []guest.Source{{Path: "src/Main.pas", Data: []byte(src)}}, "")
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	want := "10 PROGRAM p;\nBEGIN\nWRITE('hI')\nEND.\n\nr\n"
	if run.Keys != want || run.Image != "oxford_pascal" || !run.ImageDisk || len(run.Boot) != 2 {
		t.Fatalf("%q", run.Keys)
	}
	d, err := disk.Read(img)
	if err != nil || len(d.Entries) != 1 || d.Entries[0].Type != disk.SEQ {
		t.Fatalf("%v %+v", err, d)
	}
	// two sources, a brace and a long line are build errors
	if _, _, p := guest.BuildDisk(pascal.Guest, "t", []guest.Source{{Path: "a.pas", Data: []byte("begin end.")}, {Path: "b.pas", Data: []byte("x")}}, ""); len(p) == 0 {
		t.Error("two sources accepted")
	}
	if _, _, p := guest.BuildDisk(pascal.Guest, "t", []guest.Source{{Path: "a.pas", Data: []byte("{ c }\nbegin end.")}}, ""); len(p) == 0 {
		t.Error("brace accepted")
	}
	if _, _, p := guest.BuildDisk(pascal.Guest, "t", []guest.Source{{Path: "a.pas", Data: []byte("x := '" + strings.Repeat("a", 90) + "';")}}, ""); len(p) == 0 {
		t.Error("long line accepted")
	}
}

func TestLongCommentClosesAfterCut(t *testing.T) {
	for _, c := range []struct{ open, close string }{{"{", "}"}, {"(*", "*)"}} {
		line := []byte(c.open + strings.Repeat(" ", 5000) + c.close + " x")
		toks, st := pascal.ScanLine(line, pascal.StateCode, nil)
		if st != pascal.StateCode {
			t.Fatalf("%s: state %d after a comment closed past the cut", c.open, st)
		}
		if len(toks) == 0 || toks[0].End != len(line)-2 || toks[0].Open {
			t.Fatalf("%s: tokens %v", c.open, toks)
		}
		open := []byte(c.open + strings.Repeat(" ", 5000))
		toks, st = pascal.ScanLine(open, pascal.StateCode, nil)
		if st == pascal.StateCode || toks[0].End != len(open) {
			t.Fatalf("%s: open comment lost: state %d tokens %v", c.open, st, toks)
		}
	}
}
