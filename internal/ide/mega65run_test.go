package ide

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/xmega65"
)

// mega65Rig is a MEGA65 project whose xmega65 is a fake and whose ROM is a
// file of the right size: each launch sends its config to the returned
// channel and gets a fake session.
func mega65Rig(t *testing.T, files map[string]string, toml string) (*rig, chan xmega65.Config) {
	r := newRig(t, files, toml)
	dir := t.TempDir()
	exe := filepath.Join(dir, "xmega65")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rom := filepath.Join(dir, "MEGA65.ROM")
	if err := os.WriteFile(rom, make([]byte, 128<<10), 0o644); err != nil {
		t.Fatal(err)
	}
	r.set.Vice["mega65"] = exe
	if r.set.Images == nil {
		r.set.Images = map[string]string{}
	}
	r.set.Images[settings.ImageMEGA65ROM] = rom
	ch := make(chan xmega65.Config, 8)
	r.ctl.deps.LaunchMEGA65 = func(cfg xmega65.Config) (Session, error) {
		ch <- cfg
		s := newFakeSession()
		r.sessions <- s
		return s, nil
	}
	return r, ch
}

const mega65BasicProject = "machine = \"mega65\"\n[[targets]]\nsources = [\"a.bas\"]\n"

const mega65AsmProject = "machine = \"mega65\"\n[[targets]]\nsources = [\"a.asm\"]\n"

func noLaunch(t *testing.T, r *rig, ch chan xmega65.Config) {
	t.Helper()
	select {
	case cfg := <-ch:
		t.Fatalf("xmega65 launched %+v", cfg)
	case c := <-r.launches:
		t.Fatalf("VICE launched %+v", c)
	default:
	}
}

// A run of a MEGA65 project goes to xmega65 with the ROM from the
// settings, never to VICE; Stop ends it.
func TestRunMEGA65(t *testing.T) {
	r, ch := mega65Rig(t, map[string]string{"a.bas": "10 border 0\n20 print \"hi\"\n"}, mega65BasicProject)
	r.set.Emulator.Sound = false
	r.start(true)
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if !st.MEGA65 || st.X16 || !st.Running || st.Result == nil || st.Result.LoadAddress != 0x2001 {
		t.Fatalf("status %+v", st)
	}
	cfg := <-ch
	if cfg.Exe != r.set.Vice["mega65"] || cfg.PRG != st.Result.Output || cfg.ROM != r.set.Images[settings.ImageMEGA65ROM] ||
		!cfg.Mute || cfg.WorkDir != r.proj.Root {
		t.Fatalf("config %+v", cfg)
	}
	noLaunch(t, r, ch)
	// BORDER is a BASIC 65 word: $FE $3C.
	prg, err := os.ReadFile(st.Result.Output)
	if err != nil {
		t.Fatal(err)
	}
	if len(prg) < 9 || prg[6] != 0xFE || prg[7] != 0x3C {
		t.Fatalf("program % x", prg)
	}
	s := <-r.sessions
	if !r.ctl.Stop() {
		t.Fatal("nothing to stop")
	}
	if st := r.wait("stopped", func(st Status) bool { return st.Kind == KindStopped }); st.Running || s.stops == 0 {
		t.Fatalf("status %+v, stops %d", st, s.stops)
	}
}

func TestMEGA65Exited(t *testing.T) {
	r, ch := mega65Rig(t, map[string]string{"a.bas": "10 print 1\n"}, mega65BasicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	<-ch
	s := <-r.sessions
	s.end(nil, "")
	if st := r.wait("exited", func(st Status) bool { return st.Kind == KindExited }); !st.MEGA65 || st.X16 {
		t.Fatalf("status %+v", st)
	}
}

// No emulator names vice.mega65; no ROM (or a bad one) names
// images.mega65_rom; neither starts anything.
func TestMEGA65NeedsEmulatorAndROM(t *testing.T) {
	r, ch := mega65Rig(t, map[string]string{"a.bas": "10 print 1\n"}, mega65BasicProject)
	r.set.Vice = map[string]string{"mega65": filepath.Join(t.TempDir(), "missing", "xmega65")}
	r.start(true)
	if st := r.wait("no xmega65", idle); st.Kind != KindNoVice || !st.MEGA65 || st.X16 || st.SettingsKey != "vice.mega65" {
		t.Fatalf("status %+v", st)
	}
	noLaunch(t, r, ch)

	// No ROM: Xemu's built-in Open-ROMs, which refuse BASIC 65.
	r2, ch2 := mega65Rig(t, map[string]string{"a.bas": "10 print 1\n"}, mega65BasicProject)
	delete(r2.set.Images, settings.ImageMEGA65ROM)
	r2.start(true)
	if st := r2.wait("no rom", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyOpenROMs || !st.MEGA65 {
		t.Fatalf("status %+v", st)
	}
	noLaunch(t, r2, ch2)

	r3, ch3 := mega65Rig(t, map[string]string{"a.bas": "10 print 1\n"}, mega65BasicProject)
	r3.set.Images[settings.ImageMEGA65ROM] = "MEGA65.ROM"
	r3.start(true)
	if st := r3.wait("relative rom", idle); st.Kind != KindNoDialect || !st.MEGA65 || st.DialectWhy != settings.DialectWhyRelative {
		t.Fatalf("status %+v", st)
	}
	noLaunch(t, r3, ch3)
}

// What xmega65 does not do is refused: PageZero's debugger (BASIC or
// machine code), the Ultimate, a C64 BASIC extension, another machine's
// BASIC.
func TestMEGA65Refusals(t *testing.T) {
	r, ch := mega65Rig(t, map[string]string{"a.bas": "10 print 1\n"}, mega65BasicProject)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true}); err != nil {
		t.Fatal(err)
	}
	if st := r.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyBasicDebug || st.MachineName != "MEGA65" {
		t.Fatalf("basic debug: status %+v", st)
	}
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Ultimate: true}); err != nil {
		t.Fatal(err)
	}
	if st := r.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyUltimate {
		t.Fatalf("ultimate: status %+v", st)
	}
	r3, ch3 := mega65Rig(t, map[string]string{"a.bas": "#dialect basic7\n10 fast\n"}, mega65BasicProject)
	r3.start(true)
	if st := r3.wait("refused", idle); st.Kind != KindNotC64 || st.DialectMachine != "C128" {
		t.Fatalf("basic7: status %+v", st)
	}
	r4, ch4 := mega65Rig(t, map[string]string{"a.bas": "#dialect simons\n10 print 1\n"}, mega65BasicProject)
	r4.start(true)
	if st := r4.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyDialect {
		t.Fatalf("simons: status %+v", st)
	}
	noLaunch(t, r, ch)
	noLaunch(t, r3, ch3)
	noLaunch(t, r4, ch4)
}

// With the free Open-ROMs image, a BASIC 65 program (loaded at $2001) is
// refused and nothing starts; machine code at $0801 runs.
func TestMEGA65OpenROMs(t *testing.T) {
	r, ch := mega65Rig(t, map[string]string{"a.bas": "10 print 1\n"}, mega65BasicProject)
	rom := r.set.Images[settings.ImageMEGA65ROM]
	r.ctl.deps.IsOpenROMs = func(p string) bool { return p == rom }
	r.start(true)
	if st := r.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyOpenROMs || !st.MEGA65 {
		t.Fatalf("basic 65: status %+v", st)
	}
	noLaunch(t, r, ch)

	src := "        * = $0801\n        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00\n        lda #1\n        rts\n"
	r2, ch2 := mega65Rig(t, map[string]string{"a.asm": src}, mega65AsmProject)
	rom2 := r2.set.Images[settings.ImageMEGA65ROM]
	r2.ctl.deps.IsOpenROMs = func(p string) bool { return p == rom2 }
	r2.start(true)
	st := r2.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if st.Result == nil || st.Result.LoadAddress != 0x0801 {
		t.Fatalf("asm: status %+v", st)
	}
	// A ROM file the user located keeps the user's Xemu profile.
	if cfg := <-ch2; cfg.ROM != rom2 || cfg.Profile != "" {
		t.Fatalf("config %+v", cfg)
	}

	// No ROM set: Xemu's built-in Open-ROMs in PageZero's own profile.
	r4, ch4 := mega65Rig(t, map[string]string{"a.asm": src}, mega65AsmProject)
	delete(r4.set.Images, settings.ImageMEGA65ROM)
	prof := filepath.Join(t.TempDir(), "xemu-openroms")
	r4.ctl.deps.MEGA65Profile = func() (string, error) { return prof, nil }
	r4.start(true)
	r4.wait("running built-in", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if cfg := <-ch4; cfg.ROM != "" || cfg.Profile != prof {
		t.Fatalf("built-in config %+v", cfg)
	}

	// The real ROM (not detected) runs BASIC 65.
	r3, ch3 := mega65Rig(t, map[string]string{"a.bas": "10 print 1\n"}, mega65BasicProject)
	r3.ctl.deps.IsOpenROMs = func(string) bool { return false }
	r3.start(true)
	r3.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if cfg := <-ch3; cfg.Profile != "" {
		t.Fatalf("the user's ROM got PageZero's profile: %+v", cfg)
	}
}
