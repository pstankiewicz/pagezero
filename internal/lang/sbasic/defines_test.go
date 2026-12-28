package sbasic

import (
	"strings"
	"testing"
)

const defSrc = "const debug = 1\nconst name = \"x\"\nconst twice = debug * 2\nprint debug; twice\n"

func TestDefinesReplaceConst(t *testing.T) {
	out, ds := Compile([]byte(defSrc), Options{Path: "a.sbas", Overrides: map[string]int64{"debug": 0}})
	if HasErrors(ds) {
		t.Fatal(ds)
	}
	if !strings.Contains(out.Text, "print 0;0") && !strings.Contains(out.Text, "0;0") {
		t.Errorf("override not used (later const must follow it):\n%s", out.Text)
	}
	if out.Consts["debug"] != "0" || out.Consts["twice"] != "0" {
		t.Errorf("consts %v", out.Consts)
	}
	// Defines: same effect, but an unknown name is ignored.
	out, ds = Compile([]byte(defSrc), Options{Path: "a.sbas", Defines: map[string]int64{"debug": -3, "nope": 1}})
	if HasErrors(ds) || out.Consts["debug"] != "-3" {
		t.Errorf("defines: %v %v", ds, out.Consts)
	}
	// Overrides win over Defines.
	out, _ = Compile([]byte(defSrc), Options{Path: "a.sbas", Defines: map[string]int64{"debug": 5}, Overrides: map[string]int64{"debug": 7}})
	if out.Consts["debug"] != "7" {
		t.Errorf("consts %v", out.Consts)
	}
}

func TestOverridesAreChecked(t *testing.T) {
	for name, key := range map[string]string{"missing": "sb_define_unknown", "name": "sb_define_string"} {
		_, ds := Compile([]byte(defSrc), Options{Path: "a.sbas", Overrides: map[string]int64{name: 1}})
		found := 0
		for _, d := range ds {
			if d.Key == key {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%s: want one %s, got %v", name, key, ds)
		}
	}
	// Without overrides the source compiles as before.
	if _, ds := Compile([]byte(defSrc), Options{Path: "a.sbas"}); HasErrors(ds) {
		t.Error(ds)
	}
}

func TestDefinesIgnoreCase(t *testing.T) {
	for _, src := range []string{"const debug = 1\nprint debug\n", "const DEBUG = 1\nif debug then print \"d\"\nprint 1\n"} {
		out, ds := Compile([]byte(src), Options{Path: "a.sbas", Overrides: map[string]int64{"DEBUG": 0}})
		if HasErrors(ds) || out.Consts["debug"] != "0" {
			t.Errorf("override: %v %v", ds, out.Consts)
		}
		out, ds = Compile([]byte(src), Options{Path: "a.sbas", Defines: map[string]int64{"DeBuG": 0}})
		if HasErrors(ds) || out.Consts["debug"] != "0" {
			t.Errorf("define: %v %v", ds, out.Consts)
		}
	}
	_, ds := Compile([]byte(defSrc), Options{Path: "a.sbas", Overrides: map[string]int64{"debug": 0, "DEBUG": 1}})
	if !HasErrors(ds) {
		t.Error("two overrides folding to one name must be an error")
	}
}

const implicitSrc = "if debug then print \"dbg\"\nconst twice = debug * 2\nprint twice\n"

func keysOf(ds []Diagnostic) []string {
	var k []string
	for _, d := range ds {
		k = append(k, d.Key)
	}
	return k
}

func TestImplicitConstFromDefine(t *testing.T) {
	for _, o := range []Options{
		{Path: "a.sbas", Defines: map[string]int64{"debug": 1}},
		{Path: "a.sbas", Defines: map[string]int64{"DEBUG": 1}},
		{Path: "a.sbas", Overrides: map[string]int64{"debug": 1}},
	} {
		out, ds := Compile([]byte(implicitSrc), o)
		if len(ds) != 0 || !strings.Contains(out.Text, "dbg") || out.Consts["debug"] != "1" || out.Consts["twice"] != "2" {
			t.Errorf("%+v: %v %v\n%s", o, ds, out.Consts, out.Text)
		}
	}
	out, ds := Compile([]byte(implicitSrc), Options{Path: "a.sbas", Defines: map[string]int64{"debug": 0}})
	if len(ds) != 0 || strings.Contains(out.Text, "dbg") || out.Consts["twice"] != "0" {
		t.Errorf("release: %v %v\n%s", ds, out.Consts, out.Text)
	}
	// No define: debug is still a plain variable, with its warning.
	if _, ds := Compile([]byte(implicitSrc), Options{Path: "a.sbas"}); len(ds) == 0 {
		t.Error("variable warning gone without a define")
	}
	// An existing const is overridden as before.
	out, ds = Compile([]byte("const debug = 1\nprint debug\n"), Options{Path: "a.sbas", Defines: map[string]int64{"debug": 0}})
	if len(ds) != 0 || out.Consts["debug"] != "0" {
		t.Errorf("%v %v", ds, out.Consts)
	}
}

func TestImplicitConstNoWarning(t *testing.T) {
	_, ds := Compile([]byte("print debug\n"), Options{Path: "a.sbas", Defines: map[string]int64{"debug": 1}})
	if len(ds) != 0 {
		t.Errorf("%v", keysOf(ds))
	}
}

func TestDefineUnusedName(t *testing.T) {
	// A profile define the program never uses is fine; an override is a typo.
	if out, ds := Compile([]byte("print 1\n"), Options{Path: "a.sbas", Defines: map[string]int64{"nope": 1}}); len(ds) != 0 || out.Consts["nope"] != "" {
		t.Errorf("define: %v %v", ds, out.Consts)
	}
	_, ds := Compile([]byte("print 1\n"), Options{Path: "a.sbas", Overrides: map[string]int64{"nope": 1}})
	if k := keysOf(ds); len(k) != 1 || k[0] != "sb_define_unknown" {
		t.Errorf("override: %v", k)
	}
}

func TestDefineClashes(t *testing.T) {
	for name, src := range map[string]string{
		"assigned":    "x = 1\nprint x\n",
		"after then":  "if a then x = 1\n",
		"dim":         "dim x(3)\n",
		"for":         "for x = 1 to 3\nnext x\n",
		"input":       "input x\n",
		"input#":      "open 1,8,2,\"f\"\ninput#1, x\n",
		"get#":        "open 1,8,2,\"f\"\nget#1, x\n",
		"read":        "read x\ndata 1\n",
		"array read":  "print x(1)\n",
		"sub param":   "sub show(x)\nprint x\nend sub\nshow(5)\n",
		"def fn name": "def fn x(y) = y * 2\nprint fn x(2)\n",
		"def fn arg":  "def fn f(x) = x * 2\nprint fn f(2)\n",
		"label":       "x:\ngoto x\n",
		"sub":         "sub x()\nend sub\n",
		"varconst":    "var const x = 1\n",
		"local":       "proc p()\nlocal x\nx = 2\nend proc\np()\n",
		"proc param":  "proc p(x)\nprint x\nend proc\np(1)\n",
	} {
		// A call define is a build error.
		_, ds := Compile([]byte(src), Options{Path: "a.sbas", Overrides: map[string]int64{"x": 1}})
		n := 0
		for _, d := range ds {
			if d.Severity == Error && d.Key != "" {
				n++
			}
		}
		if got := keysOf(ds); !contains(got, "sb_define_clash") && name != "varconst" && name != "local" && name != "proc param" {
			t.Errorf("%s: want sb_define_clash, got %v", name, got)
		}
		if n != 1 && name != "label" && name != "sub" {
			t.Errorf("%s: want one error, got %v", name, keysOf(ds))
		}
		// A profile define is skipped with one warning, and builds.
		out, ds := Compile([]byte(src), Options{Path: "a.sbas", Defines: map[string]int64{"x": 1}})
		skipped := 0
		for _, k := range keysOf(ds) {
			if k == "sb_define_skipped" {
				skipped++
			}
		}
		if skipped != 1 || contains(keysOf(ds), "sb_define_clash") {
			t.Errorf("%s: want one sb_define_skipped, got %v", name, keysOf(ds))
		}
		if _, ok := out.Consts["x"]; ok && name != "varconst" {
			t.Errorf("%s: x must not be a const: %v", name, out.Consts)
		}
	}
	// A comparison is a use as a value, not a clash.
	if _, ds := Compile([]byte("if x = 1 then print 2\nprint x\n"), Options{Path: "a.sbas", Defines: map[string]int64{"x": 1}}); HasErrors(ds) || contains(keysOf(ds), "sb_define_skipped") {
		t.Errorf("%v", keysOf(ds))
	}
}

func contains(l []string, s string) bool {
	for _, k := range l {
		if k == s {
			return true
		}
	}
	return false
}
