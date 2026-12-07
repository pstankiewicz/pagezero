package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// TestRealVICEBasicRunTimeErrors runs a small program for each class of run
// time error, BREAK and END in a real VICE and checks that the watch of the
// run reports it at line 10 of a.bas, with the variables. It opens emulator
// windows, so it runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealVICEBasic -v
//
// Sound is the dummy device, as in every test that starts VICE.
func TestRealVICEBasicRunTimeErrors(t *testing.T) {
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

	cases := []struct {
		name string
		src  string
		kind debugger.BasicRunKind
		err  int
	}{
		{"next without for", "10 next\n", debugger.BasicRunError, 10},
		{"syntax", "10 print (\n", debugger.BasicRunError, 11},
		{"return without gosub", "10 return\n", debugger.BasicRunError, 12},
		{"out of data", "10 read a\n", debugger.BasicRunError, 13},
		{"illegal quantity", "10 a=300:poke 1024,a\n", debugger.BasicRunError, 14},
		{"overflow", "10 a=1e38*10\n", debugger.BasicRunError, 15},
		{"out of memory", "10 gosub 10\n", debugger.BasicRunError, 16},
		{"undef'd statement", "10 goto 100\n", debugger.BasicRunError, 17},
		{"bad subscript", "10 i=15:a(i)=1\n", debugger.BasicRunError, 18},
		{"redim'd array", "10 dim a(5):dim a(5)\n", debugger.BasicRunError, 19},
		{"division by zero", "10 a=1/b\n", debugger.BasicRunError, 20},
		{"type mismatch", "10 a=1+\"x\"\n", debugger.BasicRunError, 22},
		{"string too long", "10 a$=\"xxxxxxxxxxxxxxxx\":for i=1 to 9:a$=a$+a$:next\n", debugger.BasicRunError, 23},
		{"undef'd function", "10 print fn a(1)\n", debugger.BasicRunError, 27},
		{"break", "10 stop\n", debugger.BasicRunBreak, 0},
		{"end", "10 end\n", debugger.BasicRunEnd, 0},
	}

	r := newRig(t, map[string]string{"a.bas": cases[0].src}, basicProject)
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
		return vice.Launch(ctx, cfg, prog)
	}
	ctl := NewController(deps, nil)
	r.ctl = ctl
	defer ctl.Shutdown()

	wait := func(what string, cond func(Status) bool) Status {
		t.Helper()
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			if st := ctl.Status(); cond(st) {
				return st
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; status %+v", what, ctl.Status())
		return Status{}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(r.proj.Root, "a.bas"), []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			seq := ctl.Status().RuntimeSeq
			r.start(true)
			st := wait("the stop", func(st Status) bool { return st.RuntimeSeq > seq+1 && len(st.Runtime) > 0 })
			ev := st.Runtime[0]
			if ev.Kind != c.kind || ev.Err != c.err || ev.BasicLine != 10 || ev.File != "a.bas" || ev.Line != 1 {
				t.Fatalf("event %+v", ev)
			}
			if c.err == 18 {
				var found bool
				for _, v := range ev.Vars {
					found = found || v.Name == "I" && v.Value.Float == 15
				}
				if !found {
					t.Fatalf("no I = 15 in %+v", ev.Vars)
				}
			}
		})
	}
	ctl.Stop()
}
