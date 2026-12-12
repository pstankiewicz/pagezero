package sbasic

import (
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/syntax"
)

// diagAt lists "line:col key" of every error.
func diagAt(src string, o Options) []string {
	_, ds := Compile([]byte(src), o)
	var out []string
	for _, d := range ds {
		if d.Severity == Error {
			out = append(out, itoa(d.Line)+":"+itoa(d.Col)+" "+d.Key)
		}
	}
	return out
}

func TestProcErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"unterminated proc", "proc a(x)\n  print x\n", "1:1 sb_no_end"},
		{"unterminated function", "function f(x)\n  return x\n", "1:1 sb_no_end"},
		{"unterminated repeat", "repeat\n  x = 1\n", "1:1 sb_no_end"},
		{"unterminated select", "select case x\n  case 1\n", "1:1 sb_no_end"},
		{"until without repeat", "until x\n", "1:1 sb_without"},
		{"end select without select", "end select\n", "1:1 sb_without"},
		{"exit outside", "x = 1\nexit\n", "2:1 sb_exit_outside"},
		{"exit repeat outside", "do\n  exit repeat\nloop\n", "2:3 sb_exit_outside"},
		{"exit proc in function", "function f()\n  exit proc\nend function\n", "2:3 sb_exit_outside"},
		{"unknown proc", "x = 1\nfoo(1, 2)\n", "2:1 sb_no_proc"},
		{"unknown call", "call foo(1)\n", "1:6 sb_no_sub"},
		{"arg count statement", "proc p(a, b)\nend proc\np(1)\n", "3:1 sb_arg_count"},
		{"arg count expression", "function f(a)\n  return a\nend function\nprint 1 + f(1, 2)\n", "4:11 sb_arg_count"},
		{"missing argument", "proc p(a, b)\nend proc\np(1, )\n", "3:1 sb_arg_missing"},
		{"proc in expression", "proc p()\nend proc\nx = p + 1\n", "3:5 sb_proc_value"},
		{"return value in proc", "proc p()\n  return 1\nend proc\n", "2:10 sb_proc_return"},
		{"bare return in function", "function f()\n  return\nend function\n", "2:3 sb_func_return"},
		{"local outside", "local x\n", "1:1 sb_local_outside"},
		{"local twice", "proc p(a)\n  local a\nend proc\n", "2:9 sb_local_again"},
		{"local is a label", "proc p()\n  local top\nend proc\ntop:\n", "2:9 sb_local_clash"},
		{"local syntax", "proc p()\n  local a = \nend proc\n", "2:9 sb_local_syntax"},
		{"case first", "select case x\n  print 1\n  case 1\nend select\n", "2:3 sb_case_first"},
		{"case after else", "select case x\n  case else\n  case 1\nend select\n", "3:3 sb_case_after_else"},
		{"case without select", "case 1\n", "1:1 sb_without"},
		{"select without value", "select case\nend select\n", "1:1 sb_select_value"},
		{"def fn calls a function", "function f(a)\n  return a\nend function\ndef fn g(x) = f(x)\n", "4:1 sb_fn_call"},
		{"proc in proc", "proc a()\n  proc b()\n  end proc\nend proc\n", "2:3 sb_proc_nested"},
		{"proc with suffix", "proc a$()\nend proc\n", "1:1 sb_proc_syntax"},
		{"end proc closes function", "function f()\nend proc\n", "2:1 sb_without"},
		{"args not closed", "function f(a)\n  return a\nend function\nprint f(1\n", "4:7 sb_args_close"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := diagAt(c.src, Options{Path: "m.sbas"})
			found := false
			for _, g := range got {
				found = found || g == c.want
			}
			if !found {
				t.Errorf("want %q in %v", c.want, got)
			}
		})
	}
}

func TestIncludeStaysInRoot(t *testing.T) {
	fs := MapFS{"C:/proj/lib/a.sbas": "print 1\n", "C:/x.sbas": "print 2\n", "C:/proj2/b.sbas": "print 3\n"}
	o := Options{Path: `C:\proj\main.sbas`, Root: `c:\proj\`, FS: fs}
	if got := diagAt("include \"lib\\a.sbas\"\r\n", o); len(got) != 0 {
		t.Errorf("inside: %v", got)
	}
	for _, inc := range []string{`..\x.sbas`, `C:\x.sbas`, `lib\..\..\x.sbas`, `../proj2/b.sbas`} {
		got := diagAt("print 0\r\ninclude \""+inc+"\"\r\n", o)
		if len(got) != 1 || got[0] != "2:9 sb_inc_outside" {
			t.Errorf("%s: %v", inc, got)
		}
	}
	if within("/a/bc/x", "/a/b") || !within("/a/b/x", "/a/b/") || within("/a/b", "/a/b") {
		t.Error("within")
	}
}

func TestCRLFVersion2(t *testing.T) {
	src := "function f(a)\n  return a * 2\nend function\nproc p(s$)\n  local n = f(3)\n  print s$; n\nend proc\nrepeat\n  p(\"x\")\nuntil f(1) > 0\n"
	lf, lfd := Compile([]byte(src), Options{Path: "m.sbas"})
	cr, crd := Compile([]byte(strings.ReplaceAll(src, "\n", "\r\n")), Options{Path: "m.sbas"})
	if HasErrors(lfd) || lf.Text != cr.Text || len(lfd) != len(crd) {
		t.Errorf("LF:\n%s%v\nCRLF:\n%s%v", lf.Text, lfd, cr.Text, crd)
	}
}

// Calls run inner and left ones first; a statement's calls before it.
func TestEvaluationOrder(t *testing.T) {
	src := "function f(a, b)\n  return a\nend function\nfunction g(a)\n  return a\nend function\n" +
		"function h(a)\n  return a\nend function\nfunction k(a)\n  return a\nend function\n" +
		"x = f(g(1), h(2)) + k(3)\n"
	res, ds := Compile([]byte(src), Options{Path: "m.sbas", NoPack: true})
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	var order []string
	for _, l := range res.Lines {
		if n, ok := strings.CutPrefix(l.Text, "gosub "); ok {
			for name, num := range res.Labels {
				if itoa(num) == n {
					order = append(order, name)
				}
			}
		}
	}
	if strings.Join(order, " ") != "g h f k" {
		t.Errorf("order %v\n%s", order, res.Text)
	}
	last := res.Lines[len(res.Lines)-1].Text
	if !strings.HasPrefix(last, "x=") || !strings.HasSuffix(last, "+"+res.BasicName("k.return")) {
		t.Errorf("the last call's value is not read directly: %s", last)
	}
}

// A call in the THEN part runs only when the condition holds.
func TestCallAfterThenBecomesABlock(t *testing.T) {
	src := "function f(a)\n  return a\nend function\nif x > 1 then y = f(2) : print y\nprint 9\n"
	l := listing(t, src)
	if !strings.Contains(strings.Join(l, "\n"), "if(x>1)=0 then") {
		t.Errorf("%v", l)
	}
}

// Only calls that can come back to the caller save its frame.
func TestRecursionSavesOnlyInCycles(t *testing.T) {
	src := "function sq(a)\n  return a * a\nend function\nfunction sum(n)\n  if n = 0 then return 0\n  return sq(n) + sum(n - 1)\nend function\nprint sum(3)\n"
	res, ds := Compile([]byte(src), Options{Path: "m.sbas"})
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	if !strings.HasPrefix(res.Text, "10 dim ") {
		t.Errorf("no DIM of the stack:\n%s", res.Text)
	}
	sp := res.BasicName("#sp")
	if c := strings.Count(res.Text, sp+"="+sp+"+"); c != 1 {
		t.Errorf("%d pushes, want 1 (only sum calls sum):\n%s", c, res.Text)
	}
	// no recursion: no stack at all
	res, _ = Compile([]byte("function sq(a)\n  return a * a\nend function\nprint sq(sq(2))\n"), Options{Path: "m.sbas"})
	if strings.Contains(res.Text, "dim") {
		t.Errorf("a stack without recursion:\n%s", res.Text)
	}
}

func TestLocalNamesForTheEditor(t *testing.T) {
	src := "x = 1\nproc p(x, s$)\n  local n\n  print x; s$; n\nend proc\np(2, \"a\")\nprint x\n"
	res, ds := Compile([]byte(src), Options{Path: "m.sbas"})
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	s, ok := res.Subs["p"]
	if !ok || s.Kind != "proc" || s.Line != 2 || s.End != 5 || strings.Join(s.Params, ",") != "x,s$" || strings.Join(s.Locals, ",") != "n" {
		t.Fatalf("%+v", s)
	}
	inner, outer := res.BasicNameAt("m.sbas", 4, "x"), res.BasicNameAt("m.sbas", 7, "x")
	if inner == outer || outer != "x" || inner != res.BasicName("p.x") {
		t.Errorf("x inside %q, outside %q", inner, outer)
	}
	if got := res.BasicNameAt("m.sbas", 4, "S$"); !strings.HasSuffix(got, "$") || got == "s$" {
		t.Errorf("s$ inside: %q", got)
	}
	if long, ok := res.SourceName(inner); !ok || long != "p.x" {
		t.Errorf("SourceName(%q) = %q %v", inner, long, ok)
	}
	if long, ok := res.SourceName(strings.TrimSuffix(res.BasicNameAt("m.sbas", 4, "s$"), "$") + "$"); !ok || long != "p.s$" {
		t.Errorf("SourceName of s$: %q %v", long, ok)
	}
}

func TestSourceMapOfCalls(t *testing.T) {
	src := "function f(a)\n  return a + 1\nend function\nprint 1\nx = f(f(2))\nprint x\n"
	res, ds := Compile([]byte(src), Options{Path: "m.sbas", NoPack: true})
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	// every generated piece of line 5 maps to line 5
	n5, ok := res.BasicLine("m.sbas", 5)
	if !ok {
		t.Fatal("no BASIC line for line 5")
	}
	n6, _ := res.BasicLine("m.sbas", 6)
	for n := n5; n < n6; n += 10 {
		if p, ok := res.SourceOf(n); !ok || p.Line != 5 {
			t.Errorf("BASIC %d maps to %+v", n, p)
		}
	}
	if n6-n5 < 50 {
		t.Errorf("lines %d..%d: the calls are not separate pieces", n5, n6)
	}
	if n2, ok := res.BasicLine("m.sbas", 2); !ok || n2 >= n5 {
		t.Errorf("the function body: %d %v", n2, ok)
	}
}

func TestGeneratedLinesFit80(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("function f(alpha, beta, gamma, delta, epsilon$, zeta$)\n  return alpha\nend function\n")
	sb.WriteString("function r(n)\n  local a, b, c, d, e$, g$\n  if n = 0 then return 0\n  return r(n - 1) + f(a + 1000, b * 2000, c - 3000, d / 4000, e$ + \"long text\", g$)\nend function\n")
	sb.WriteString("print r(3) + f(11111, 22222, 33333, 44444, \"aaaaaaaaaaaa\", \"bbbbbbbbbbbbb\")\n")
	res, ds := Compile([]byte(sb.String()), Options{Path: "m.sbas"})
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	for _, d := range ds {
		if d.Code == CodeScreen || d.Code == CodeLong {
			t.Errorf("%v", d)
		}
	}
	for _, l := range res.Lines {
		if _, listed := measure(nil, l.Text); listed+len(itoa(l.Number))+1 > 80 {
			t.Errorf("line %d is %d characters: %s", l.Number, listed, l.Text)
		}
	}
	// the line limit
	_, ds = Compile([]byte(sb.String()), Options{Path: "m.sbas", Start: 63900, Step: 10})
	found := false
	for _, d := range ds {
		found = found || d.Code == CodeLineNumber && d.Severity == Error
	}
	if !found {
		t.Errorf("no line number error: %v", ds)
	}
}

func TestSoftWordsColour(t *testing.T) {
	for _, c := range []struct {
		line string
		kind syntax.Kind
		n    int // index of the token checked
	}{
		{"proc draw(x)", syntax.Keyword, 0},
		{"proc = 1", syntax.Plain, -1},
		{"  case 1, 2", syntax.Keyword, 0},
		{"case = 3", syntax.Plain, -1},
		{"select case x", syntax.Keyword, 1},
		{"repeat", syntax.Keyword, 0},
		{"end function", syntax.Keyword, 1},
		{"if a then exit proc", syntax.Keyword, 3},
	} {
		toks, _ := Lexer{}.Lex([]byte(c.line), 0, nil)
		if c.n < 0 {
			for _, tk := range toks {
				if tk.Start == 0 && tk.Kind == syntax.Keyword {
					t.Errorf("%q: the name is a keyword", c.line)
				}
			}
			continue
		}
		if c.n >= len(toks) || toks[c.n].Kind != c.kind {
			t.Errorf("%q: %+v", c.line, toks)
		}
	}
}

// In Simons' BASIC PROC and END PROC stay the dialect's; FUNCTION works.
func TestDialectKeepsItsProc(t *testing.T) {
	src := "function twice(a)\n  return a * 2\nend function\nprint twice(4)\nstart:\nend proc\n"
	res, prg := compileDialect(t, src, basic.Simons)
	if !strings.Contains(res.Text, "end proc") || !strings.Contains(res.Text, "gosub") || len(prg) == 0 {
		t.Errorf("%s", res.Text)
	}
}

// A SELECT value that is a call result goes to a temporary: a call in a
// CASE would change the result variable.
func TestSelectOfACallKeepsItsValue(t *testing.T) {
	l := strings.Join(listing(t, "function f(a)\n  return a\nend function\nselect case f(1)\n  case f(2)\n    print 2\nend select\n"), "\n")
	if !strings.Contains(l, "ca=") {
		t.Errorf("no temporary:\n%s", l)
	}
}
