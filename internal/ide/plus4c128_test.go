package ide

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func targetRig(t *testing.T, id, src string) *rig {
	r := newRig(t, map[string]string{"a.bas": src}, "machine = \""+id+"\"\n[[targets]]\nsources = [\"a.bas\"]\n")
	exe := filepath.Join(t.TempDir(), "x"+id)
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.set.Vice[id] = exe
	return r
}

// A Plus/4 or C128 run starts the machine's emulator with its model; its
// own BASIC (3.5, 7.0) runs, loaded where that BASIC starts. The C128
// always starts in C128 mode (+go64 before any option of the user).
func TestRunPlus4AndC128(t *testing.T) {
	for _, c := range []struct {
		id, model string
		load      uint16
		args      []string
	}{
		{"plus4", "plus4", 0x1001, nil},
		{"c128", "c128", 0x1C01, []string{"+go64"}},
	} {
		r := targetRig(t, c.id, "10 color 0,1\n")
		r.start(true)
		st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
		if st.Result == nil || st.Result.LoadAddress != c.load || st.Result.Dialect == "" {
			t.Fatalf("%s: status %+v", c.id, st)
		}
		cfg := <-r.launches
		if cfg.Exe != r.set.Vice[c.id] || cfg.Model != c.model || cfg.Memory != "" || len(cfg.SIDChips) != 0 ||
			cfg.JamMonitor || cfg.InjectPRG || !slices.Equal(cfg.ExtraArgs, c.args) {
			t.Fatalf("%s: config %+v", c.id, cfg)
		}
		if prog := <-r.progs; prog.Path != st.Result.Output {
			t.Fatalf("%s: program %+v", c.id, prog)
		}
	}
}

func TestPlus4NoViceNamesItsKey(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, "machine = \"plus4\"\n[[targets]]\nsources = [\"a.bas\"]\n")
	r.set.Vice = map[string]string{"plus4": filepath.Join(t.TempDir(), "missing", "xplus4")}
	r.start(true)
	if st := r.wait("no vice", idle); st.Kind != KindNoVice || st.SettingsKey != "vice.plus4" {
		t.Fatalf("status %+v", st)
	}
}

// BASIC 7.0 in a Plus/4 project is the C128's: it is not run.
func TestPlus4RefusesOtherMachineBASIC(t *testing.T) {
	r := targetRig(t, "plus4", "#dialect basic7\n10 fast\n")
	r.start(true)
	st := r.wait("refused", idle)
	if st.Kind != KindNotC64 || st.DialectMachine != "C128" || st.MachineName != "Plus/4" {
		t.Fatalf("status %+v", st)
	}
	select {
	case cfg := <-r.launches:
		t.Fatalf("launched %+v", cfg)
	default:
	}
}

func TestC128RefusesC64Only(t *testing.T) {
	r := targetRig(t, "c128", "10 print 1\n")
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", idle)
	if st.Kind != KindC64Only || st.C64Only != C64OnlyBasicDebug || st.MachineName != "C128" {
		t.Fatalf("debug: status %+v", st)
	}
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Ultimate: true}); err != nil {
		t.Fatal(err)
	}
	st = r.wait("refused", idle)
	if st.Kind != KindC64Only || st.C64Only != C64OnlyUltimate {
		t.Fatalf("ultimate: status %+v", st)
	}
	r2 := targetRig(t, "plus4", "#dialect simons\n10 print 1\n")
	r2.start(true)
	if st := r2.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyDialect {
		t.Fatalf("simons: status %+v", st)
	}
}
