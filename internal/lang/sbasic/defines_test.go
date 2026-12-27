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
