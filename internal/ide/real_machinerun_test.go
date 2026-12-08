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

const machineProject = "[[targets]]\nsources = [\"a.asm\"]\nassembler = \"acme\"\n"

// stub is the BASIC line "10 SYS 2061" that starts the code at $080D.
const stub = "*=$0801\n!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n"

// TestRealVICEMachineRunTimeErrors runs a small assembler program for each
// class of run time error of the CPU in a real VICE (assembled with ACME)
// and checks that the watch of the run reports it at the right line of
// a.asm. It opens emulator windows, so it runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealVICEMachine -v
//
// Sound is the dummy device, as in every test that starts VICE.
func TestRealVICEMachineRunTimeErrors(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		code string // after the stub, from $080D
		kind debugger.MachineKind
		line int // 1-based line of a.asm
	}{
		{"jam", " sei\n !byte $02\n", debugger.MachineJAM, 4},
		{"brk", " sei\n lda #1\n brk\n", debugger.MachineBRK, 5},
		{"stack overflow", " sei\nloop: jsr loop\n", debugger.MachineStackOver, 4},
		{"stack underflow", " sei\n ldx #$ff\n txs\n pla\n jmp *\n", debugger.MachineStackUnder, 6},
		{"jump into unloaded memory", " sei\n jmp $c800\n", debugger.MachineBadJump, 4},
		{"rts to a bogus address", " sei\n lda #$c7\n pha\n lda #$ff\n pha\n rts\n", debugger.MachineBadReturn, 8},
		{"execution in I/O", " sei\n jmp $d800\n", debugger.MachineIOExec, 4},
	}

	r := newRig(t, map[string]string{"a.asm": stub + cases[0].code}, machineProject)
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

	wait := func(t *testing.T, what string, cond func(Status) bool) Status {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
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
			if err := os.WriteFile(filepath.Join(r.proj.Root, "a.asm"), []byte(stub+c.code), 0o644); err != nil {
				t.Fatal(err)
			}
			seq := ctl.Status().RuntimeSeq
			r.start(true)
			st := wait(t, "the error", func(st Status) bool { return st.RuntimeSeq > seq+1 && len(st.Runtime) > 0 })
			var ev *debugger.MachineEvent
			var file string
			var line int
			for _, re := range st.Runtime {
				if re.Machine != nil && re.Machine.Kind == c.kind && ev == nil {
					ev, file, line = re.Machine, re.File, re.Line
				}
			}
			if ev == nil {
				var got []debugger.MachineEvent
				for _, re := range st.Runtime {
					if re.Machine != nil {
						got = append(got, *re.Machine)
					}
				}
				t.Fatalf("no %v event in %+v", c.kind, got)
			}
			if c.line > 0 && (file != "a.asm" || line != c.line) {
				t.Fatalf("at %s:%d, want a.asm:%d (event %+v)", file, line, c.line, ev)
			}
		})
	}
	ctl.Stop()
}
