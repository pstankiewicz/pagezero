package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/settings"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// TestRealVICERunWithoutSysLine runs the INC example of the help (a PRG at
// $C000 with no BASIC SYS line) in a real VICE, plain and under the debugger:
// the counter byte must change, so the program really ran. Opt-in:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealVICERunWithoutSys -v
func TestRealVICERunWithoutSysLine(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	const src = "*=$c000\n inc lo\n bne skip\n inc hi\nskip lda lo\n sta $d020\n rts\nlo !byte 0\nhi !byte 0\n"
	const lo = 0xC00F // the counter byte (code: 3+2+3+3+3+1 = 15 bytes)
	for _, debug := range []bool{false, true} {
		name := "run"
		if debug {
			name = "debug"
		}
		t.Run(name, func(t *testing.T) {
			r := newRig(t, map[string]string{"a.asm": src}, zpasmProject)
			deps := DefaultDeps()
			deps.LoadSettings = func() (settings.Settings, error) {
				s := settings.Default()
				s.Vice["c64"] = exe
				return s, nil
			}
			deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
				cfg.SoundDevice = "dummy"
				cfg.StartTimeout = 60 * time.Second
				cfg.StopTimeout = 10 * time.Second
				s, err := vice.Launch(ctx, cfg, prog)
				if err != nil {
					return nil, err
				}
				return s, nil
			}
			ctl := NewController(deps, nil)
			r.ctl = ctl
			defer ctl.Shutdown()
			if err := ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: debug}); err != nil {
				t.Fatal(err)
			}
			var st Status
			for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
				st = ctl.Status()
				if st.Kind == KindRunning && !st.Busy && (st.SysStarted || st.NoStart) {
					break
				}
			}
			if !st.SysStarted || st.SysStart != 0xC000 || st.NoStart {
				t.Fatalf("status %+v", st)
			}
			s := vice.Active()
			if s == nil {
				t.Fatal("no active session")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			var got byte
			for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
				mem, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: lo, End: lo})
				_ = s.Client().Resume(ctx)
				if err == nil && len(mem) == 1 && mem[0] != 0 {
					got = mem[0]
					break
				}
			}
			if got != 1 {
				scr, _ := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0400, End: 0x0400 + 999})
				_ = s.Client().Resume(ctx)
				t.Logf("screen:\n%s", vice.ScreenText(scr))
				t.Fatalf("the counter is %d, want 1: the program did not run once", got)
			}
			ctl.Stop()
		})
	}
}
