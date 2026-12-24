package sbasic

import (
	"strings"
	"testing"
)

func diagKeys(ds []Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Key)
	}
	return out
}

func TestConstIfBlockFalseDropsThen(t *testing.T) {
	src := "const debug = 0\nx = 1\nif debug then\n  print \"dbg\"\nend if\nprint x\n"
	eqLines(t, listing(t, src), []string{"10 x=1:print x"})
}

func TestConstIfBlockTrueKeepsThen(t *testing.T) {
	src := "const debug = 1\nx = 1\nif debug then\n  print \"dbg\"\nelse\n  print \"rel\"\nend if\nprint x\n"
	eqLines(t, listing(t, src), []string{"10 x=1:print\"dbg\":print x"})
}

func TestConstIfBlockFalseKeepsElse(t *testing.T) {
	src := "const debug = 0\nif debug then\n  print \"dbg\"\nelse\n  print \"rel\"\nend if\nprint 2\n"
	eqLines(t, listing(t, src), []string{"10 print\"rel\":print 2"})
}

func TestConstIfElseifChain(t *testing.T) {
	src := "const mode = 2\nif mode = 1 then\n  print 1\nelseif mode = 2 then\n  print 2\nelse\n  print 3\nend if\n"
	eqLines(t, listing(t, src), []string{"10 print 2"})
	src = "const mode = 3\nif mode = 1 then\n  print 1\nelse if mode = 2 then\n  print 2\nelse\n  print 3\nend if\n"
	eqLines(t, listing(t, src), []string{"10 print 3"})
}

func TestConstIfElseifNonConstant(t *testing.T) {
	src := "const mode = 0\nif mode then\n  print 1\nelseif k > 1 then\n  print 2\nelse\n  print 3\nend if\nprint 4\n"
	got := strings.Join(listing(t, src), "\n")
	if strings.Contains(got, "print 1") || !strings.Contains(got, "if k<=1 then") ||
		!strings.Contains(got, "print 2") || !strings.Contains(got, "print 3") || !strings.Contains(got, "print 4") {
		t.Errorf("unexpected listing:\n%s", got)
	}
}

func TestConstIfNestedInDroppedBlock(t *testing.T) {
	src := "const d = 0\nif d then\n  if k > 1 then\n    print 1\n  else\n    print 2\n  end if\n  print 3\nelse\n  print 4\nend if\nprint 5\n"
	eqLines(t, listing(t, src), []string{"10 print 4:print 5"})
	// constant IF inside a kept branch
	src = "const d = 1\nconst e = 0\nif d then\n  if e then\n    print 1\n  end if\n  print 2\nend if\n"
	eqLines(t, listing(t, src), []string{"10 print 2"})
	// elseif after a taken branch is dropped, with nested ifs
	src = "const d = 1\nif d then\n  print 1\nelseif k then\n  if j then\n    print 2\n  end if\nelse\n  print 3\nend if\nprint 4\n"
	eqLines(t, listing(t, src), []string{"10 print 1:print 4"})
}

func TestConstIfConditionForms(t *testing.T) {
	cases := []struct {
		cond string
		keep bool
	}{
		{"debug", true}, {"debug = 1", true}, {"debug <> 0", true}, {"not debug", true}, {"not (debug = 1)", false},
		{"debug and 0", false}, {"debug or 0", true}, {"debug * 2 - 2 = 0", true}, {"debug * 2 - 2", false},
		{"name$ = \"ab\"", true}, {"name$ <> \"ab\"", false}, {"name$ + \"c\" = \"abc\"", true},
		{"(1 < 2) and (3 > 2)", true}, {"-1", true}, {"0", false},
	}
	for _, c := range cases {
		src := "const debug = 1\nconst name$ = \"ab\"\nif " + c.cond + " then\n  print 7\nend if\nprint 8\n"
		want := "10 print 8"
		if c.keep {
			want = "10 print 7:print 8"
		}
		eqLines(t, listing(t, src), []string{want})
	}
}

func TestConstIfNotConstant(t *testing.T) {
	for _, cond := range []string{"x", "x = 1", "debug and x", "debug ^ 2", "peek(1) = 1", "debug = \"a\"", "1 / 0"} {
		src := "const debug = 1\nif " + cond + " then\n  print 7\nend if\n"
		got := strings.Join(listing(t, src), "\n")
		if !strings.Contains(got, "then") {
			t.Errorf("%q folded: %s", cond, got)
		}
	}
}

func TestConstIfOneLine(t *testing.T) {
	src := "const debug = 0\nif debug then print \"dbg\"\nprint 1\n"
	eqLines(t, listing(t, src), []string{"10 print 1"})
	src = "const debug = 1\nif debug then print \"dbg\":print 2\nprint 1\n"
	eqLines(t, listing(t, src), []string{"10 print\"dbg\":print 2:print 1"})
	src = "const debug = 1\ndo\n  k = k + 1\n  if debug then exit do\nloop\nprint 1\n"
	got := strings.Join(listing(t, src), "\n")
	if strings.Contains(got, "if") {
		t.Errorf("test left: %s", got)
	}
}

func TestConstIfOneLineLabel(t *testing.T) {
	src := "const debug = 1\nif debug then top\nprint 1\ntop:\nprint 2\n"
	got := strings.Join(listing(t, src), "\n")
	if !strings.Contains(got, "goto") || strings.Contains(got, "if") {
		t.Errorf("unexpected: %s", got)
	}
}

func TestConstIfDroppedCodeIsSilent(t *testing.T) {
	// a variable read only in dropped code, and a bad statement there: no diagnostics
	src := "const debug = 0\nif debug then\n  print ghost\n  nonsense words here\nend if\nprint 1\n"
	_, ds := compile(src)
	if len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
	// asm in a dropped block is not assembled
	src = "const debug = 0\nif debug then\n  asm $c000\n    a9 00 60\n  end asm\nend if\nprint 1\n"
	res, ds := compile(src)
	if len(ds) != 0 || strings.Contains(res.Text, "sys") {
		t.Errorf("asm kept: %v %q", ds, res.Text)
	}
}

func TestConstIfLabelInDroppedBlock(t *testing.T) {
	src := "const debug = 0\nif debug then\ndbg:\n  print 1\nend if\ngoto dbg\n"
	_, ds := compile(src)
	if k := diagKeys(ds); len(k) != 1 || k[0] != "sb_label_dropped" {
		t.Errorf("diagnostics: %v", ds)
	}
	// not referenced: fine
	src = "const debug = 0\nif debug then\ndbg:\n  print 1\nend if\nprint 2\n"
	if _, ds := compile(src); len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
	// referenced only from dropped code: fine
	src = "const debug = 0\nif debug then\ndbg:\n  print 1\n  goto dbg\nend if\nprint 2\n"
	if _, ds := compile(src); len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
}

func TestConstIfDefinitionInDroppedBlock(t *testing.T) {
	src := "const debug = 0\nif debug then\n  sub dbg()\n    print 1\n  end sub\nend if\nprint 2\n"
	if _, ds := compile(src); len(diagKeys(ds)) == 0 || diagKeys(ds)[0] != "sb_def_dropped" {
		t.Errorf("diagnostics: %v", ds)
	}
}

func TestConstIfUnterminatedStillReported(t *testing.T) {
	_, ds := compile("const debug = 0\nif debug then\n  print 1\n")
	if k := diagKeys(ds); len(k) != 1 || k[0] != "sb_no_end" {
		t.Errorf("diagnostics: %v", ds)
	}
}

func TestGlobalReadInSubNotReportedWhenAssignedLater(t *testing.T) {
	src := "sub show()\n  print row, col\nend sub\nrow = 1\ncol = 2\ncall show()\n"
	if _, ds := compile(src); len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
	// proc and function bodies too
	src = "proc show()\n  print row\nend proc\nfunction f()\n  return col + 1\nend function\nrow = 1\ncol = 2\nshow()\nprint f()\n"
	if _, ds := compile(src); len(ds) != 0 {
		t.Errorf("diagnostics: %v", ds)
	}
}

func TestUnassignedStillReported(t *testing.T) {
	// never assigned anywhere
	src := "sub show()\n  print ghost\nend sub\ncall show()\n"
	if k := diagKeys(func() []Diagnostic { _, ds := compile(src); return ds }()); len(k) != 1 || k[0] != "sb_unassigned_n" {
		t.Errorf("never assigned: %v", k)
	}
	// outside a sub the order of the text still counts
	src = "print row\nrow = 1\n"
	if _, ds := compile(src); len(ds) != 1 {
		t.Errorf("main code: %v", ds)
	}
	// a proc parameter is assigned by the call
	src = "proc p(a)\n  print a\nend proc\np(1)\n"
	if _, ds := compile(src); len(ds) != 0 {
		t.Errorf("param: %v", ds)
	}
}

func TestExitDoShort(t *testing.T) {
	got := strings.Join(listing(t, "do\n  if r < 0 then exit do\n  r = r + 1\nloop\nprint 1\n"), "\n")
	if strings.Contains(got, "goto") && strings.Contains(got, "then goto") {
		t.Errorf("then goto left: %s", got)
	}
	if !strings.Contains(got, "if r<0 then ") {
		t.Errorf("unexpected: %s", got)
	}
	got = strings.Join(listing(t, "for i = 1 to 9\n  if i = 3 then exit for\nnext i\n"), "\n")
	if strings.Contains(got, "then goto") {
		t.Errorf("then goto left: %s", got)
	}
	got = strings.Join(listing(t, "start:\nif a then goto start\n"), "\n")
	if !strings.Contains(got, "if a then 10") {
		t.Errorf("user goto: %s", got)
	}
	// ON ... GOTO and a plain GOTO keep their keyword
	got = strings.Join(listing(t, "a:\nb:\nif k then on k goto a, b\n"), "\n")
	if !strings.Contains(got, "on k goto") {
		t.Errorf("on goto: %s", got)
	}
}

func TestLoopConditionNegation(t *testing.T) {
	cases := []struct{ src, want string }{
		{"do\n  get ke$\nloop until ke$ <> \"\"\n", "10 get ke$:if ke$=\"\"then 10"},
		{"do\n  get ke$\nloop while ke$ = \"\"\n", "10 get ke$:if ke$=\"\"then 10"},
		{"do\n  r = r + 1\nloop until r >= 6\n", "10 r=r+1:if r<6 then 10"},
		{"do\n  r = r + 1\nloop until r < 6\n", "10 r=r+1:if r>=6 then 10"},
		{"do\n  r = r + 1\nloop until r > 6\n", "10 r=r+1:if r<=6 then 10"},
		{"do\n  r = r + 1\nloop until r <= 6\n", "10 r=r+1:if r>6 then 10"},
		{"do\n  r = r + 1\nloop until r = 6\n", "10 r=r+1:if r<>6 then 10"},
		{"do\n  r = r + 1\nloop until r <> 6\n", "10 r=r+1:if r=6 then 10"},
		{"do\n  r = r + 1\nloop until r\n", "10 r=r+1:if r=0 then 10"},
		{"do\n  r = r + 1\nloop until r + 1\n", "10 r=r+1:if r+1=0 then 10"},
		{"do\n  r = r + 1\nloop until a < 1 and b > 2\n", "10 r=r+1:if(a<1andb>2)=0 then 10"},
		{"do\n  r = r + 1\nloop until a < 1 or b > 2\n", "10 r=r+1:if(a<1orb>2)=0 then 10"},
		{"do\n  r = r + 1\nloop until not a\n", "10 r=r+1:if(nota)=0 then 10"},
		{"do\n  r = r + 1\nloop until not a = 1\n", "10 r=r+1:if(nota=1)=0 then 10"},
		{"do\n  r = r + 1\nloop until a < b = c\n", "10 r=r+1:if(a<b=c)=0 then 10"},
		{"do\n  r = r + 1\nloop until (a < 1)\n", "10 r=r+1:if(a<1)=0 then 10"},
		{"do\n  r = r + 1\nloop until (a < 1) * 2 = 3\n", "10 r=r+1:if(a<1)*2<>3 then 10"},
	}
	for _, c := range cases {
		got := listing(t, c.src)
		norm := func(s string) string { return strings.ReplaceAll(s, " ", "") }
		if len(got) < 1 || norm(got[0]) != norm(c.want) {
			t.Errorf("%q: got %q want %q", c.src, got, c.want)
		}
	}
}

// TestNegatedMatchesTruthTable checks the negation against the constant
// folder over every pair of small values: AND, OR and NOT stay bitwise.
func TestNegatedMatchesTruthTable(t *testing.T) {
	c := &compiler{consts: map[string]string{}}
	exprs := []string{
		"%a < %b", "%a > %b", "%a = %b", "%a <> %b", "%a <= %b", "%a >= %b",
		"%a + 1 < %b * 2", "%a", "%a - %b", "(%a < %b) and (%b < 3)", "(%a < %b) or (%b < 1)",
		"not (%a < %b)", "not %a", "%a and %b", "%a or %b", "%a < %b and %b > 0", "(%a = %b) + 1",
	}
	for _, e := range exprs {
		for a := -2; a <= 2; a++ {
			for b := -2; b <= 2; b++ {
				text := strings.NewReplacer("%a", itoa(a), "%b", itoa(b)).Replace(e)
				toks, _ := scanLine(nil, text, 0, 0, false, nil)
				want, ok := c.foldCond(toks)
				if !ok {
					t.Fatalf("%q does not fold", text)
				}
				neg := negated(toks, tok{})
				got, ok := c.foldCond(neg)
				if !ok {
					t.Fatalf("negation of %q does not fold", text)
				}
				if got == want {
					t.Errorf("%q: negation has the same truth %v", text, got)
				}
			}
		}
	}
}
