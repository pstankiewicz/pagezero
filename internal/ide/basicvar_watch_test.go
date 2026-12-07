package ide

import (
	"testing"

	"pagezero/internal/ide/idetest"
)

func TestBasicVarText(t *testing.T) {
	cases := []struct {
		in    string
		basic bool
		name  string
		ok    bool
	}{
		{"var A$", false, "A$", true},
		{"VAR n%(2)", true, "n%(2)", true},
		{"count", true, "count", true},
		{"count", false, "", false},
		{"$d020", true, "", false},
		{"r $d020", true, "", false},
		{"rw 4096", true, "", false},
		{"w", true, "w", true},
		{"", true, "", false},
	}
	for _, c := range cases {
		name, ok := basicVarText(c.in, c.basic)
		if name != c.name || ok != c.ok {
			t.Errorf("%q basic=%v: %q %v, want %q %v", c.in, c.basic, name, ok, c.name, c.ok)
		}
	}
}

func TestAddWatchBasicVariable(t *testing.T) {
	fake := idetest.New()
	d := newDebug(fake, &Breakpoints{}, nil, true, nil)
	d.start()
	defer d.Close()
	if err := d.AddWatch("name$"); err != nil {
		t.Fatal(err)
	}
	waitCond(t, "the watch is added", func() bool { return fake.Count("AddBasicVarWatch") == 1 })
	if got := fake.Calls(); got[len(got)-1] != "AddBasicVarWatch NA$" && fake.Count("AddBasicVarWatch NA$") != 1 {
		t.Errorf("calls %v", got)
	}
	if err := d.AddWatch("var 1x"); err == nil {
		t.Error("a bad variable name was accepted")
	}
}
