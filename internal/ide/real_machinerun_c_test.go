package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
)

// TestRealVICEMachineRunTimeErrorsC runs C programs built by oscar64 that
// call a function pointer into unloaded RAM and into I/O space, in a real
// VICE, and checks that the watch reports each at the line of the call:
//
//	PAGEZERO_VICE_TESTS=1 PAGEZERO_C_TOOLS=1 PAGEZERO_OSCAR64=/path/oscar64 \
//	go test ./internal/ide/ -run RealVICEMachineRunTimeErrorsC -v
//
// It skips cleanly when VICE or oscar64 is not available.
func TestRealVICEMachineRunTimeErrorsC(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	tweak := cCompilerTweak(t, toolchain.Oscar64)
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	if exe, err = filepath.Abs(exe); err != nil {
		t.Fatal(err)
	}
	// the call is on line 6
	const prog = "typedef void (*func)(void);\n\nint main(void)\n{\n    func f = (func)%ADDR%;\n    f();\n    return 0;\n}\n"
	const callLine = 6
	cases := []struct {
		name string
		addr string
		kind debugger.MachineKind
	}{
		{"jump into unloaded memory", "0xc800", debugger.MachineBadJump},
		{"execution in I/O", "0xd800", debugger.MachineIOExec},
	}
	r := newRig(t, map[string]string{"src/main.c": strings.Replace(prog, "%ADDR%", cases[0].addr, 1)},
		"[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\nsources = [\"src/main.c\"]\n")
	deps := DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.Vice["c64"] = exe
		tweak(&s)
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, p vice.Program) (Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		return vice.Launch(ctx, cfg, p)
	}
	ctl := NewController(deps, nil)
	r.ctl = ctl
	defer ctl.Shutdown()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := strings.Replace(prog, "%ADDR%", c.addr, 1)
			if err := os.WriteFile(filepath.Join(r.proj.Root, "src", "main.c"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			seq := ctl.Status().RuntimeSeq
			r.start(true)
			deadline := time.Now().Add(40 * time.Second)
			for time.Now().Before(deadline) {
				st := ctl.Status()
				if st.RuntimeSeq > seq+1 {
					for _, re := range st.Runtime {
						if re.Machine != nil && re.Machine.Kind == c.kind {
							if re.File != "src/main.c" || re.Line != callLine {
								t.Fatalf("event at %s:%d, want src/main.c:%d", re.File, re.Line, callLine)
							}
							return
						}
					}
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Fatalf("no %v event; status %+v", c.kind, ctl.Status())
		})
	}
	ctl.Stop()
}
