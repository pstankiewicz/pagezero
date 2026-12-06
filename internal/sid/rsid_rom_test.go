package sid

import (
	"os"
	"os/exec"
	"testing"

	"pagezero/internal/vicerom"
)

// realROMs loads the ROM images of the local VICE or skips the test. Like the
// other tests with the real ROMs, it needs PAGEZERO_VICE_TESTS=1.
func realROMs(t *testing.T) *ROMs {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") == "" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run with the ROMs of the local VICE")
	}
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("VICE (x64sc) is not installed")
	}
	if _, err := vicerom.Find(exe, vicerom.Basic); err != nil {
		t.Skip("no BASIC ROM in this VICE:", err)
	}
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip("ROMs:", err)
	}
	return roms
}

// An RSID tune runs on a machine that has booted the real KERNAL when the ROM
// images are there: CHROUT prints on the screen, the interrupt is the KERNAL's,
// the screen already shows the boot text. Without the images the stand-in
// KERNAL runs the same tune (the other tests of the engine).
func TestRSIDStartsOnABootedMachineWithTheROMs(t *testing.T) {
	roms := realROMs(t)
	const base = 0x1000
	code := cat(
		lda('Z'), jsr(0xFFD2), // CHROUT: the real KERNAL puts a Z on the screen
		rts(),
	)
	f := sidFile{magic: "RSID", load: base, init: base, data: code}
	for _, pal := range []bool{true, false} {
		cfg := Config{ROMs: roms, Video: VideoPAL}
		if !pal {
			cfg.Video = VideoNTSC
		}
		e, _ := newTestEngine(t, f, cfg)
		if !e.m.hasROM {
			t.Fatal("an RSID tune with valid ROMs does not run on them")
		}
		if err := e.Start(1); err != nil {
			t.Fatal(err)
		}
		runFrames(t, e, 5)
		scr := e.m.ram[0x0400 : 0x0400+1000]
		if !e.m.screenShowsReady() {
			t.Errorf("pal=%v: the screen of the booted machine does not show READY", pal)
		}
		found := false
		for _, c := range scr {
			if c == 26 { // screen code of Z
				found = true
			}
		}
		if !found {
			t.Errorf("pal=%v: the Z of CHROUT is not on the screen", pal)
		}
		// The KERNAL's own interrupt is running: it counts the jiffy clock.
		if e.m.ram[0xA2] == 0 && e.m.ram[0xA1] == 0 {
			t.Errorf("pal=%v: the jiffy clock does not run", pal)
		}
	}
}

// A second start does not boot again (the boot cache), and the tune sees the
// same machine.
func TestRSIDBootComesFromTheCache(t *testing.T) {
	roms := realROMs(t)
	f := sidFile{magic: "RSID", load: 0x1000, init: 0x1000, data: cat(lda(1), sta(0x0300), rts())}
	e, _ := newTestEngine(t, f, Config{ROMs: roms})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	before := bootCache.boots
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	if bootCache.boots != before {
		t.Error("the second start booted again")
	}
	runFrames(t, e, 2)
	if e.m.ram[0x0300] != 1 {
		t.Error("the init routine did not run")
	}
}

// A PSID tune keeps the stand-in KERNAL even with the images.
func TestPSIDIgnoresTheROMs(t *testing.T) {
	roms := realROMs(t)
	f := sidFile{magic: "PSID", load: 0x1000, init: 0x1000, data: cat(rts())}
	e, _ := newTestEngine(t, f, Config{ROMs: roms})
	if e.m.hasROM {
		t.Error("a PSID tune runs on the real ROMs")
	}
}
