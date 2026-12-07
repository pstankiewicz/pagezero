package debugger

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRealBasicVarWatchWedge watches a BASIC variable in a program that has
// taken over the statement vector at $0308, as the BASIC extensions (Simons'
// BASIC and the like) do: every statement then goes through a routine of
// the extension. The dialect cartridge images are the user's own and none is
// at hand, so a three-byte wedge (JMP $A7E4) stands in for them; the watch
// must find the changes the same way.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealBasicVarWatchWedge -v
func TestRealBasicVarWatchWedge(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	const (
		tokEq   = 0xB2
		tokGoto = 0x89
		tokFor  = 0x81
		tokNext = 0x82
		tokData = 0x83
		tokRead = 0x87
		tokPoke = 0x97
		tokTo   = 0xA4
		tokPlus = 0xAA
	)
	setup := []byte{tokFor, 'I', tokEq, '0', tokTo, '2', ':', tokRead, 'B', ':',
		tokPoke, '4', '9', '3', '8', '0', tokPlus, 'I', ',', 'B', ':', tokNext, ':',
		tokPoke, '7', '7', '7', ',', '1', '9', '2'}
	prg := basicPRG(
		basicLine{5, setup},
		basicLine{6, []byte{tokData, '7', '6', ',', '2', '2', '8', ',', '1', '6', '7'}}, // JMP $A7E4, poked to $C0E4: the vector's low byte stays, so one POKE of its high byte moves it
		basicLine{10, []byte{'A', tokEq, '1'}},
		basicLine{20, []byte{'Z', tokEq, '2'}}, // another variable: the table moves
		basicLine{30, []byte{'A', tokEq, '1'}}, // the same value: no stop
		basicLine{40, []byte{'A', tokEq, '5'}},
		basicLine{50, []byte{tokGoto, '5', '0'}},
	)
	path := filepath.Join(t.TempDir(), "wedge.prg")
	e.must(os.WriteFile(path, prg, 0o600))
	if _, err := e.dbg.AddBasicVarWatch(ctx, BasicVarSpec{Var: "A"}); err != nil {
		t.Fatal(err)
	}
	e.must(e.dbg.Autostart(ctx, path, AutostartOptions{}))
	for _, line := range []int{10, 40} {
		st, err := e.dbg.WaitStopped(ctx)
		e.must(err)
		if st.Reason != ReasonBasicVar || st.BasicLine != line {
			t.Fatalf("want a change of A in line %d, got reason %v line %d", line, st.Reason, st.BasicLine)
		}
		e.must(e.dbg.Continue(ctx))
	}
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if st, err := e.dbg.WaitStopped(short); err == nil {
		t.Fatalf("an unexpected stop: %v at line %d", st.Reason, st.BasicLine)
	}
}
