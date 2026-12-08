package ide

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/vice"
)

const vic20Project = "machine = \"vic20\"\nexpansion = \"8k\"\n[[targets]]\nsources = [\"a.bas\"]\n"

func vic20Rig(t *testing.T) *rig {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, vic20Project)
	exe := filepath.Join(t.TempDir(), "xvic")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.set.Vice["vic20"] = exe
	return r
}

// A VIC-20 run starts xvic with the machine's model and RAM expansion, and
// the BASIC program loads where the expansion puts BASIC.
func TestRunVIC20(t *testing.T) {
	r := vic20Rig(t)
	r.set.Emulator.Video = "ntsc"
	r.start(true)
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if st.Result == nil || st.Result.LoadAddress != 0x1201 {
		t.Fatalf("status %+v", st)
	}
	cfg := <-r.launches
	if cfg.Exe != r.set.Vice["vic20"] || cfg.Model != "vic20ntsc" || cfg.Memory != "8k" || cfg.Video != vice.NTSC ||
		len(cfg.SIDChips) != 0 || cfg.JamMonitor || cfg.InjectPRG {
		t.Fatalf("config %+v", cfg)
	}
	if prog := <-r.progs; prog.Path != st.Result.Output {
		t.Fatalf("program %+v", prog)
	}
}

func TestVIC20NoViceNamesItsKey(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, vic20Project)
	r.set.Vice = map[string]string{"vic20": filepath.Join(t.TempDir(), "missing", "xvic")}
	r.start(true)
	if st := r.wait("no vice", idle); st.Kind != KindNoVice || st.SettingsKey != "vice.vic20" {
		t.Fatalf("status %+v", st)
	}
}

func TestVIC20RefusesC64Only(t *testing.T) {
	r := vic20Rig(t)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", idle)
	if st.Kind != KindC64Only || st.C64Only != C64OnlyBasicDebug || st.MachineName != "VIC-20" {
		t.Fatalf("debug: status %+v", st)
	}
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Ultimate: true}); err != nil {
		t.Fatal(err)
	}
	st = r.wait("refused", idle)
	if st.Kind != KindC64Only || st.C64Only != C64OnlyUltimate {
		t.Fatalf("ultimate: status %+v", st)
	}
	select {
	case cfg := <-r.launches:
		t.Fatalf("launched %+v", cfg)
	default:
	}
}
