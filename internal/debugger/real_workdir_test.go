package debugger

import (
	"context"
	"os"
	"testing"
	"time"

	"pagezero/internal/vice"
)

// TestRealAutostartLeavesNoFiles runs a debug session whose program is
// autostarted through the binary monitor in VICE's default PRG mode, as the
// debugger does, and checks that VICE wrote nothing to its working
// directory. The launch's identity check once used the resource that names
// the disk image of PRG mode 2, and every such autostart left a D64 there.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealAutostartLeavesNoFiles -v
func TestRealAutostartLeavesNoFiles(t *testing.T) {
	cfg := realConfig(t)
	cfg.WorkDir = t.TempDir()
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dbg, err := Attach(ctx, vs.Client(), Options{})
	if err != nil {
		vs.Stop()
		t.Fatal(err)
	}
	prg := writePRG(t, loopPRG)
	if _, err := dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: addrSub}); err != nil {
		t.Fatal(err)
	}
	if err := dbg.Autostart(ctx, prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true}); err != nil {
		t.Fatal(err)
	}
	st, err := dbg.WaitStopped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.PC != addrSub {
		t.Fatalf("stopped at %#04x", st.PC)
	}
	dbg.Close()
	if err := vs.Stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	ents, err := os.ReadDir(cfg.WorkDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		t.Errorf("VICE left %q in its working directory", e.Name())
	}
}
