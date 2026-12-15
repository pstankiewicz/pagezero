package ui

import (
	"reflect"
	"testing"
)

func TestSplitImportPaths(t *testing.T) {
	cases := map[string][]string{
		`a.prg,b.prg`:      {"a.prg", "b.prg"},
		`"a,b.prg", c.prg`: {"a,b.prg", " c.prg"},
		`"a,b.prg"`:        {"a,b.prg"},
		`"open,ended`:      {"open,ended"},
		`C:\x\y.prg,d.prg`: {`C:\x\y.prg`, "d.prg"},
	}
	for in, want := range cases {
		if got := splitImportPaths(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
