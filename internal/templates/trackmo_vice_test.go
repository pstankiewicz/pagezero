package templates_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// TestRealVICETrackmoTemplate builds the trackmo template with a real spin
// and boots the disk in a real VICE with true drive emulation: part 2 is
// loaded by the loader call of part 1 and leaves $5A at $C000. Opt in with
// PAGEZERO_VICE_TESTS=1 and PAGEZERO_TEST_SPIN=<spin> (x64sc on PATH; sound
// is the dummy device, ROMs come from the VICE install).
func TestRealVICETrackmoTemplate(t *testing.T) {
	spin := os.Getenv("PAGEZERO_TEST_SPIN")
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" || spin == "" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 and PAGEZERO_TEST_SPIN to run against a real VICE and spin")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	p := create(t, "trackmo")
	s := settings.Default()
	s.Tools.Spindle = spin
	res, err := build.Build(context.Background(), p, "demo", build.Options{Settings: s, Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", TrueDrive: true, StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
	sess, err := vice.Launch(context.Background(), cfg, vice.Program{Path: res.Output})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Stop()
	deadline := time.Now().Add(90 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		got, err := sess.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xc000, End: 0xc000})
		cancel()
		if err := sess.Client().Resume(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err == nil && len(got) == 1 && got[0] == 0x5a {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("part 2 never ran; last read % x", got)
		}
		<-time.After(100 * time.Millisecond)
	}
}
