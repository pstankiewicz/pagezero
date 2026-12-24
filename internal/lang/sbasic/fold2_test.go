package sbasic

import (
	"strings"
	"testing"
)

func TestConstExpressions(t *testing.T) {
	src := "const screen_base = 1024\nconst cursor = screen_base + 40 + 6 * 40 + 5\nconst half = (cursor - 1) / 2\n" +
		"const name$ = \"ab\" + \"cd\"\nconst flag = 3 > 2\nconst mixed = (1 + 2) * (3 + 4) and 255\n" +
		"print cursor; half; name$; flag; mixed\n"
	res, ds := compile(src)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	want := map[string]string{"cursor": "1309", "half": "654", "name$": `"abcd"`, "flag": "-1", "mixed": "21"}
	for k, v := range want {
		if res.Consts[k] != v {
			t.Errorf("const %s = %q, want %q", k, res.Consts[k], v)
		}
	}
	// literals keep working
	if res, _ := compile("const pi = 3.14159\nconst n = -5\nprint pi; n\n"); res.Consts["pi"] != "3.14159" || res.Consts["n"] != "-5" {
		t.Errorf("literals: %v", res.Consts)
	}
}

func TestConstExpressionErrors(t *testing.T) {
	for _, src := range []string{
		"const a = x + 1\n",                      // a variable
		"const a = 1 / 3\n",                      // not a whole number
		"const a = 1 / 0\n",                      // division by zero
		"const a = later + 1\nconst later = 2\n", // a later const
		"const a = 2 ^ 3\n",                      // not folded
		"const a = peek(1)\n",                    // a function
		"const a = 1 +\n",                        // incomplete
		"const a = 99999 * 99999\n",              // beyond what the C64 keeps exact
		"const a = \"x\" + 1\n",                  // mixed types
	} {
		got := diagAt(src, Options{Path: "m.sbas"})
		if len(got) == 0 || !strings.HasSuffix(got[0], "sb_const_expr") {
			t.Errorf("%q: %v", src, got)
		}
	}
}

func TestFoldInExpressions(t *testing.T) {
	cases := []struct{ src, want string }{
		{"const data_line = 63\nx = peek(data_line + 1)\n", "10 x=peek(64)"},
		{"const map_a = 49152\nx = map_a + 20 + o\n", "10 x=49172+o"},
		{"const sb = 1024\nconst co = 54272\nx = sb + 999 + co\n", "10 x=56295"},
		{"x = 2 * 3 + y\n", "10 x=6+y"},
		{"x = y + 2 * 3\n", "10 x=y+6"},
		{"x = y - 2 * 3\n", "10 x=y-6"},
		{"x = (1 + 2) * (3 + 4)\n", "10 x=21"},
		{"print (1 + 2);y\n", "10 print 3;y"},
		{"poke 53280, 5 - 5\n", "10 poke 53280,0"},
		{"sys 49152 + 12\n", "10 sys 49164"},
		{"a(1 + 2) = 7\n", "10 a(3)=7"},
		{"x = 5 - 3 - y\n", "10 x=2-y"},
		// left to right evaluation and float behaviour: nothing is reordered
		{"x = y + 1 + 2\n", "10 x=y+1+2"},
		{"x = y * 2 * 3\n", "10 x=y*2*3"},
		{"x = 2 + 3 * y\n", "10 x=2+3*y"},
		{"x = y ^ 2 * 3 + 1\n", "10 x=y^2*3+1"},
		{"x = 2 * 3 ^ y\n", "10 x=2*3^y"},
		{"x = 1 / 3 + y\n", "10 x=1/3+y"},
		{"x = 0.5 + 0.25 + y\n", "10 x=0.5+0.25+y"},
		{"x = y ^ -2 * 3\n", "10 x=y^-2*3"},
		{"x = (1 - 3) ^ y\n", "10 x=(-2)^y"},
		{"x = peek (1 + 2)\n", "10 x=peek(3)"},
		{"x$ = \"a\" + \"b\"\n", "10 x$=\"a\"+\"b\""},
		{"data 1 + 2, 3\n", "10 data 1 + 2, 3"},
	}
	for _, c := range cases {
		got := listing(t, c.src)
		if len(got) != 1 || strings.ReplaceAll(got[0], " ", "") != strings.ReplaceAll(c.want, " ", "") {
			t.Errorf("%q: got %q want %q", c.src, got, c.want)
		}
	}
}

// TestFoldKeepsValues evaluates the original and the folded expression over
// a grid of values with the constant folder and compares them.
func TestFoldKeepsValues(t *testing.T) {
	c := &compiler{consts: map[string]string{}}
	exprs := []string{"1 + 2 * 3 + %v", "(4 - 1) * (2 + 2) - %v", "10 - 4 - 3 - %v", "6 / 3 + %v * 2", "2 * 3 + 4 * %v", "%v + 2 * 3 - 1"}
	for _, e := range exprs {
		for v := -3; v <= 3; v++ {
			text := strings.ReplaceAll(e, "%v", itoa(v))
			toks, _ := scanLine(nil, text, 0, 0, false, nil)
			want, ok := c.foldCond(toks)
			_ = want
			if !ok {
				t.Fatalf("%q", text)
			}
			folded := foldRuns(toks)
			if len(folded) >= len(toks) && !strings.Contains(e, "6 / 3") {
				t.Errorf("%q not folded", text)
			}
			a, _ := c.foldValueOf(toks)
			b, _ := c.foldValueOf(folded)
			if a != b {
				t.Errorf("%q: %v became %v", text, a, b)
			}
		}
	}
}

func TestJumpOverLinesCollapse(t *testing.T) {
	src := "print 1\nend\nsub a()\n  print 2\nend sub\nsub b()\n  print 3\nend sub\nproc p()\n  print 4\nend proc\n"
	got := strings.Join(listing(t, src), "\n")
	if strings.Count(got, "goto") != 0 {
		t.Errorf("goto left:\n%s", got)
	}
	// the code before falls into the subs: one jump-over is needed, to the end
	src = "print 1\nsub a()\n  print 2\nend sub\nsub b()\n  print 3\nend sub\nprint 9\n"
	l := listing(t, src)
	if n := strings.Count(strings.Join(l, "\n"), "goto"); n != 1 {
		t.Errorf("want one goto:\n%s", strings.Join(l, "\n"))
	}
	// a jump over subs at the end of the program is END
	src = "print 1\nsub a()\n  print 2\nend sub\n"
	got = strings.Join(listing(t, src), "\n")
	if strings.Contains(got, "goto") || !strings.Contains(got, "end") {
		t.Errorf("end of program:\n%s", got)
	}
	// the end line is kept for a jump that is more than a GOTO
	src = "print 1\nif k then done\nsub a()\n  print 2\nend sub\ndone:\n"
	if got = strings.Join(listing(t, src), "\n"); !strings.Contains(got, "then") {
		t.Errorf("%s", got)
	}
}

func TestJumpOverUserLabelBeforeSub(t *testing.T) {
	src := "goto lib\nlib:\nsub a()\n  print 2\nend sub\nprint 5\n"
	l := listing(t, src)
	// lib must still jump past the sub, to PRINT 5
	text := strings.Join(l, "\n")
	if !strings.Contains(text, "print 5") || strings.Contains(text, "goto 0") {
		t.Errorf("%s", text)
	}
}
