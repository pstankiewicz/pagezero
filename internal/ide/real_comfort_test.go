package ide

import (
	"context"
	"fmt"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// A second Run uses the running VICE (same process, the new program runs),
// and Restart Program resets and starts the program again:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealComfort -v
func TestRealComfortReuseAndRestart(t *testing.T) {
	r := newRealDebug(t, map[string]string{"main.asm": fmt.Sprintf(reloadSrc, 1)}, reloadProject)
	run := func() {
		t.Helper()
		seq := r.ctl.Status().Seq
		if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true}); err != nil {
			t.Fatal(err)
		}
		r.waitKind("running", KindRunning, seq)
	}
	run()
	read := r.plainReader()
	r.waitMem("start", read, 0xC100, 1)
	first := vice.Active()
	if first == nil {
		t.Fatal("no session")
	}
	pid := first.PID()

	r.src(7)
	run()
	if vice.Active() != first || vice.Active().PID() != pid {
		t.Fatal("a second VICE was started")
	}
	r.waitMem("new program", read, 0xC100, 7)

	// Restart: scribble on the start counter; a restart sets it to 1 again.
	set := func(v byte) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer func() { _ = first.Client().Resume(ctx) }()
		if err := first.Client().MemorySet(ctx, binmon.MemMain, 0, 0xC101, []byte{v}, false); err != nil {
			t.Fatal(err)
		}
	}
	set(0x55)
	seq := r.ctl.Status().Seq
	if err := r.ctl.Restart(); err != nil {
		t.Fatal(err)
	}
	r.waitKind("restart", KindRunning, seq)
	r.waitMem("restarted", read, 0xC101, 1)
	if vice.Active() != first {
		t.Fatal("restart started another VICE")
	}
}
