package debugger

import (
	"os"
	"path/filepath"
	"testing"
)

// A change made by the last statement of the program is reported when the
// program ends and BASIC returns to its prompt.
func TestRealBasicVarWatchProgramEnd(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	prg := basicPRG(
		basicLine{10, []byte{'N', 0xB2, '4', '2'}},
	)
	path := filepath.Join(t.TempDir(), "end.prg")
	e.must(os.WriteFile(path, prg, 0o600))
	if _, err := e.dbg.AddBasicVarWatch(ctx, BasicVarSpec{Var: "N"}); err != nil {
		t.Fatal(err)
	}
	e.must(e.dbg.Autostart(ctx, path, AutostartOptions{}))
	st, err := e.dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBasicVar || st.BasicLine != 10 {
		t.Fatalf("reason %v line %d", st.Reason, st.BasicLine)
	}
}
