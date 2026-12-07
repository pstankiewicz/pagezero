package debugger

// The way a BASIC program is started on a machine a loader has prepared (the
// disk version of TSB): no reset, the program goes in through the monitor. The
// breakpoint on a BASIC line is set before it runs.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealInject -v

import (
	"context"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/basicload"
)

func TestRealInjectBasicLine(t *testing.T) {
	cfg := realConfig(t)
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := basicload.WaitReady(wctx, vs.Client()); err != nil {
		vs.Stop()
		t.Fatal(err)
	}
	dbg, err := Attach(wctx, vs.Client(), Options{})
	if err != nil {
		vs.Stop()
		t.Fatal(err)
	}
	t.Cleanup(func() { dbg.Close(); vs.Stop() })
	e := &realEnv{t: t, vice: vs, dbg: dbg}
	ctx := e.ctx()
	path := cartProgram(t)
	if _, err := dbg.AddBreakpoint(ctx, BreakpointSpec{Basic: true, BasicLine: 20}); err != nil {
		t.Fatal(err)
	}
	e.must(dbg.Autostart(ctx, path, AutostartOptions{Inject: true}))
	st, err := dbg.WaitStopped(ctx)
	e.must(err)
	if st.Reason != ReasonBreakpoint || st.BasicLine != 20 {
		t.Fatalf("%+v", st)
	}
}
