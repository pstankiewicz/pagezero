package ide

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/x16emu"
)

// x16Rig is a Commander X16 project whose x16emu is a fake: each launch
// sends its config to the returned channel and gets a fake session.
func x16Rig(t *testing.T, files map[string]string, toml string) (*rig, chan x16emu.Config) {
	r := newRig(t, files, toml)
	exe := filepath.Join(t.TempDir(), "x16emu")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.set.Vice["x16"] = exe
	ch := make(chan x16emu.Config, 8)
	r.ctl.deps.LaunchX16 = func(cfg x16emu.Config) (Session, error) {
		ch <- cfg
		s := newFakeSession()
		r.sessions <- s
		return s, nil
	}
	return r, ch
}

const x16BasicProject = "machine = \"x16\"\n[[targets]]\nsources = [\"a.bas\"]\n"

const x16AsmProject = "machine = \"x16\"\n[[targets]]\nsources = [\"a.asm\"]\n"

// A run of an X16 project goes to x16emu, never to VICE: the PRG with
// -run, in the project folder, muted when the sound is off.
func TestRunX16(t *testing.T) {
	r, ch := x16Rig(t, map[string]string{"a.bas": "10 screen 1\n20 print \"hi\"\n"}, x16BasicProject)
	r.set.Emulator.Sound = false
	r.start(true)
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if !st.X16 || st.X16Debug || !st.Running || st.Result == nil || st.Result.LoadAddress != 0x0801 {
		t.Fatalf("status %+v", st)
	}
	cfg := <-ch
	if cfg.Exe != r.set.Vice["x16"] || cfg.PRG != st.Result.Output || !cfg.Run || cfg.Debug || !cfg.Mute ||
		cfg.WorkDir != r.proj.Root {
		t.Fatalf("config %+v", cfg)
	}
	select {
	case c := <-r.launches:
		t.Fatalf("VICE launched %+v", c)
	default:
	}
	// The X16 BASIC word is tokenized as $CE $xx (SCREEN is $CE $86).
	prg, err := os.ReadFile(st.Result.Output)
	if err != nil {
		t.Fatal(err)
	}
	if len(prg) < 9 || prg[6] != 0xCE || prg[7] != 0x86 {
		t.Fatalf("program % x", prg)
	}

	// Stop ends x16emu like VICE; a second run replaces the first.
	s := <-r.sessions
	r.start(true)
	r.wait("second run", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	<-ch
	if s.stops == 0 {
		t.Fatal("the first x16emu was not stopped")
	}
	if !r.ctl.Stop() {
		t.Fatal("nothing to stop")
	}
	if st := r.wait("stopped", func(st Status) bool { return st.Kind == KindStopped }); st.Running {
		t.Fatalf("status %+v", st)
	}
}

// x16emu closed by the user is reported as x16emu's exit.
func TestX16Exited(t *testing.T) {
	r, ch := x16Rig(t, map[string]string{"a.bas": "10 print 1\n"}, x16BasicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	<-ch
	s := <-r.sessions
	s.end(nil, "")
	if st := r.wait("exited", func(st Status) bool { return st.Kind == KindExited }); !st.X16 {
		t.Fatalf("status %+v", st)
	}
}

func TestX16NoEmulatorNamesItsKey(t *testing.T) {
	r, ch := x16Rig(t, map[string]string{"a.bas": "10 print 1\n"}, x16BasicProject)
	r.set.Vice = map[string]string{"x16": filepath.Join(t.TempDir(), "missing", "x16emu")}
	r.start(true)
	if st := r.wait("no x16emu", idle); st.Kind != KindNoVice || !st.X16 || st.SettingsKey != "vice.x16" {
		t.Fatalf("status %+v", st)
	}
	select {
	case cfg := <-ch:
		t.Fatalf("launched %+v", cfg)
	default:
	}
}

// Debug of machine code starts x16emu's own debugger at the first
// breakpoint: x16emu has no remote interface, so nothing else is driven.
func TestX16DebugStartsAtFirstBreakpoint(t *testing.T) {
	src := "        * = $0801\n        !byte $0b,$08,$01,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n        lda #1\n        stz $02\n        rts\n"
	r, ch := x16Rig(t, map[string]string{"a.asm": src}, x16AsmProject)
	r.ctl.Breakpoints.Toggle("a.asm", 4)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if st.Result == nil || !st.Result.OK {
		t.Fatalf("status %+v", st)
	}
	cfg := <-ch
	if !cfg.Debug || !cfg.HasAt || cfg.DebugAt != 0x080F {
		t.Fatalf("config %+v", cfg)
	}
	if !st.X16 || !st.X16Debug || !st.X16HasAt || st.X16DebugAt != 0x080F || st.Debug.Active {
		t.Fatalf("status %+v", st)
	}
	// The 65C02 instruction was assembled: STZ zp is $64.
	prg, err := os.ReadFile(st.Result.Output)
	if err != nil {
		t.Fatal(err)
	}
	if off := 2 + 0x080F - 0x0801; len(prg) <= off+1 || prg[off] != 0x64 || prg[off+1] != 0x02 {
		t.Fatalf("program % x", prg)
	}
}

// What only VICE and the C64 do is refused: the BASIC debugger, the
// Ultimate, another machine's BASIC.
func TestX16RefusesC64Only(t *testing.T) {
	r, ch := x16Rig(t, map[string]string{"a.bas": "10 print 1\n"}, x16BasicProject)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true}); err != nil {
		t.Fatal(err)
	}
	if st := r.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyBasicDebug || st.MachineName != "X16" {
		t.Fatalf("debug: status %+v", st)
	}
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Ultimate: true}); err != nil {
		t.Fatal(err)
	}
	if st := r.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyUltimate {
		t.Fatalf("ultimate: status %+v", st)
	}
	r2, ch2 := x16Rig(t, map[string]string{"a.bas": "#dialect basic7\n10 fast\n"}, x16BasicProject)
	r2.start(true)
	if st := r2.wait("refused", idle); st.Kind != KindNotC64 || st.DialectMachine != "C128" {
		t.Fatalf("basic7: status %+v", st)
	}
	r3, ch3 := x16Rig(t, map[string]string{"a.bas": "#dialect simons\n10 print 1\n"}, x16BasicProject)
	r3.start(true)
	if st := r3.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyDialect {
		t.Fatalf("simons: status %+v", st)
	}
	for _, c := range []chan x16emu.Config{ch, ch2, ch3} {
		select {
		case cfg := <-c:
			t.Fatalf("launched %+v", cfg)
		default:
		}
	}
}

// The sound toggle does not talk to x16emu through VICE's monitor.
func TestX16SoundToggleLeavesX16emu(t *testing.T) {
	r, ch := x16Rig(t, map[string]string{"a.bas": "10 print 1\n"}, x16BasicProject)
	called := false
	path := filepath.Join(t.TempDir(), "settings.toml")
	r.ctl.deps.SettingsPath = func() (string, error) { return path, nil }
	r.ctl.deps.SetSound = func(ctx context.Context, s Session, on bool) error { called = true; return nil }
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	<-ch
	if _, applied, err := r.ctl.ToggleSound(); err != nil || applied || called {
		t.Fatalf("applied=%v err=%v called=%v", applied, err, called)
	}
}
