package debugger

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRealBasicVarWatch watches BASIC variables in a real VICE: simple,
// array element and string. Creating other variables moves the arrays (BASIC
// shifts its table), storing the same value is no change, and every stop
// names the BASIC line that did the store.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealBasicVarWatch -v
func TestRealBasicVarWatch(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	const (
		tokEq   = 0xB2
		tokGoto = 0x89
		tokDim  = 0x86
	)
	prg := basicPRG(
		basicLine{10, []byte{'A', tokEq, '1'}},
		basicLine{20, []byte{tokDim, 'C', '(', '3', ')'}},
		basicLine{30, []byte{'C', '(', '1', ')', tokEq, '5'}},
		basicLine{40, []byte{'D', tokEq, '3'}},                // creates D after the array: the array moves
		basicLine{50, []byte{'C', '(', '1', ')', tokEq, '5'}}, // the same value: no stop
		basicLine{60, []byte{'C', '(', '2', ')', tokEq, '7'}},
		basicLine{70, []byte{'A', '$', tokEq, '"', 'H', 'I', '"'}}, // another table move
		basicLine{80, []byte{'C', '(', '1', ')', tokEq, '9'}},
		basicLine{90, []byte{'A', tokEq, '1'}}, // the same value again
		basicLine{100, []byte{tokGoto, '1', '0', '0'}},
	)
	path := filepath.Join(t.TempDir(), "vars.prg")
	e.must(os.WriteFile(path, prg, 0o600))
	for _, v := range []string{"A", "C(1)", "A$"} {
		if _, err := e.dbg.AddBasicVarWatch(ctx, BasicVarSpec{Var: v}); err != nil {
			t.Fatal(err)
		}
	}
	e.must(e.dbg.Autostart(ctx, path, AutostartOptions{}))
	for _, want := range []struct {
		line int
		v    string
	}{{10, "A"}, {30, "C(1)"}, {70, "A$"}, {80, "C(1)"}} {
		st, err := e.dbg.WaitStopped(ctx)
		e.must(err)
		if st.Reason != ReasonBasicVar || st.BasicLine != want.line || len(st.Points) != 1 {
			t.Fatalf("want a change of %s in line %d, got reason %v line %d points %v", want.v, want.line, st.Reason, st.BasicLine, st.Points)
		}
		for _, p := range e.dbg.Points() {
			if p.ID == st.Points[0] && p.Var != want.v && p.Var != "CO(1)" {
				t.Errorf("the stop is of %s, want %s", p.Var, want.v)
			}
		}
		e.must(e.dbg.Continue(ctx))
	}
	// Nothing else changes: the program loops.
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if st, err := e.dbg.WaitStopped(short); err == nil {
		t.Fatalf("an unexpected stop: %v at line %d", st.Reason, st.BasicLine)
	}
}
