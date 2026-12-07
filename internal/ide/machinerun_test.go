package ide

import (
	"context"
	"errors"
	"testing"

	"pagezero/internal/debugger"
)

const machineSrc = "*=$0801\n!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n sei\n jmp $c800\n"

const zpasmProject = "[[targets]]\nsources = [\"a.asm\"]\nassembler = \"zpasm\"\n"

// machineRig is a rig whose plain assembler runs are watched by a fake.
func machineRig(t *testing.T, watchErr error) (*rig, chan debugger.MachineWatchOptions, chan string) {
	t.Helper()
	r := newRig(t, map[string]string{"a.asm": machineSrc}, zpasmProject)
	opts := make(chan debugger.MachineWatchOptions, 4)
	starts := make(chan string, 4)
	r.ctl.deps.WatchMachine = func(ctx context.Context, s Session, opt debugger.MachineWatchOptions) (MachineWatcher, error) {
		opts <- opt
		if watchErr != nil {
			return nil, watchErr
		}
		return &fakeWatch{}, nil
	}
	r.ctl.deps.StartProgram = func(ctx context.Context, s Session, path string) error {
		starts <- path
		return nil
	}
	return r, opts, starts
}

func TestMachineRunIsWatched(t *testing.T) {
	r, opts, starts := machineRig(t, nil)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	cfg := <-r.launches
	if !cfg.JamMonitor {
		t.Error("VICE was not told to stop at a JAM")
	}
	// The PRG comes later through the monitor; it must be injected then,
	// not loaded from the emulated drive at real speed.
	if !cfg.InjectPRG {
		t.Error("VICE was not told to inject the PRG autostarted later")
	}
	if prog := <-r.progs; prog.Path != "" {
		t.Fatalf("VICE was asked to start %q itself", prog.Path)
	}
	opt := <-opts
	if opt.Notify == nil || len(opt.Loaded) != 1 || opt.Loaded[0][0] != 0x0801 {
		t.Fatalf("options %+v", opt)
	}
	if p := <-starts; p == "" {
		t.Fatal("the program was not started")
	}
	// a jump from the JMP at $0810 into nowhere is shown at its line
	opt.Notify(debugger.MachineEvent{Kind: debugger.MachineBadJump, PC: 0xC800, From: 0x080E, Caller: -1})
	st := r.wait("the error", func(st Status) bool { return len(st.Runtime) == 1 })
	ev := st.Runtime[0]
	if ev.Machine == nil || ev.Machine.Kind != debugger.MachineBadJump || ev.File != "a.asm" || ev.Line != 4 {
		t.Fatalf("event %+v (machine %+v)", ev, ev.Machine)
	}
	// a stop of the old watch that comes late is dropped
	r.start(true)
	r.wait("running again", func(st Status) bool { return st.Kind == KindRunning && !st.Busy && len(st.Runtime) == 0 })
	opt.Notify(debugger.MachineEvent{Kind: debugger.MachineJAM, PC: 0x080D, Caller: -1, From: -1})
	if st := r.ctl.Status(); len(st.Runtime) != 0 {
		t.Fatalf("stale event %+v", st.Runtime)
	}
}

func TestMachineRunWithoutWatchStillStarts(t *testing.T) {
	r, _, starts := machineRig(t, errors.New("no monitor"))
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if p := <-starts; p == "" {
		t.Fatal("the program was not started")
	}
}

func TestMachineDebugRunIsNotWatched(t *testing.T) {
	r, opts, _ := machineRig(t, nil)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("done", idle)
	select {
	case <-opts:
		t.Fatal("a debug run was watched")
	default:
	}
}
