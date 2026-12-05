package sid

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/machine"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The badline and sprite DMA model is checked against a real VICE (x64sc):
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/sid -run VICECross -v
//
// The same program runs in VICE and in the model. It waits for a raster line,
// starts CIA 1 timer A, runs a delay of fixed length that ends well inside a
// line, and stores the timer. The timer counts every cycle, the delay stretches
// by the cycles the VIC takes from the CPU, so the difference between two
// variants of the program (screen on or off, a sprite or none) is the number of
// stolen cycles. VICE brings its own ROMs and the program uses none of the
// KERNAL beyond the BASIC stub that starts it.

// crossProgram builds the PRG. d011 is the value written to $D011, sprite
// tells whether sprite 0 is on (Y = $65). The delay is 14 raster lines of the
// video standard.
func crossProgram(d011 byte, sprite bool, lineLen int) []byte {
	var spr []byte
	if sprite {
		spr = cat(lda(0x65), sta(0xD001), lda(0x01), sta(0xD015))
	}
	waitLine := func(line byte) []byte {
		// loop: LDA $D012 : CMP #line : BNE loop
		return []byte{0xAD, 0x12, 0xD0, 0xC9, line, 0xD0, 0xF9}
	}
	// DEX BNE is 5 cycles a pass: the delay is about 14 lines and ends in the
	// first cycles of a line that is not a badline.
	iter := lineLen * 14 / 5
	code := cat(
		sei(),
		lda(0x7F), sta(0xDC0D), sta(0xDD0D), ldaAbs(0xDC0D), ldaAbs(0xDD0D),
		lda(0x00), sta(0xD01A),
		lda(d011), sta(0xD011),
		spr,
		waitLine(0x20), waitLine(0x60),
		lda(0xFF), sta(0xDC04), sta(0xDC05),
		lda(0x11), sta(0xDC0E), // start timer A, force load
		ldx(byte(iter)), []byte{0xCA, 0xD0, 0xFD}, // DEX BNE
		lda(0x00), sta(0xDC0E),
		ldaAbs(0xDC04), sta(0xC000),
		ldaAbs(0xDC05), sta(0xC001),
		lda(0x55), sta(0xC002),
		jmp(0), // to itself, patched below
	)
	n := len(code)
	code[n-2], code[n-1] = byte(0x0810+n-3), byte((0x0810+n-3)>>8)
	stub := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00}
	for len(stub) < 0x0810-0x0801+2 {
		stub = append(stub, 0)
	}
	return append(stub, code...)
}

// modelTimer runs the program in the model and returns the elapsed timer
// count.
func modelTimer(t *testing.T, prg []byte, pal bool) int {
	t.Helper()
	tm, clock, mains := machine.C64.PAL, uint64(palClockHz), uint64(50)
	if !pal {
		tm, clock, mains = machine.C64.NTSC, ntscClockHz, 60
	}
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, clock, mains)
	copy(m.ram[0x0801:], prg[2:])
	m.cpu.PC = 0x0810
	m.cpu.Cycles = 12345 // an arbitrary start inside a frame
	for i := 0; i < 5_000_000 && m.ram[0xC002] != 0x55; i++ {
		m.sync()
		m.cpu.Step()
	}
	if m.ram[0xC002] != 0x55 {
		t.Fatal("the program did not finish in the model")
	}
	return 0xFFFF - (int(m.ram[0xC001])<<8 | int(m.ram[0xC000]))
}

func viceTimer(t *testing.T, cfg vice.Config, prg []byte) int {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cross.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(4 * time.Second) // let it boot and start the program
	deadline := time.Now().Add(60 * time.Second)
	var lastErr error
	var last []byte
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		b, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xC000, End: 0xC002})
		cancel()
		lastErr, last = err, b
		if err == nil && len(b) == 3 && b[2] == 0x55 {
			return 0xFFFF - (int(b[1])<<8 | int(b[0]))
		}
		// Every read halts the emulation for a moment; polling fast keeps a
		// starting machine from ever booting.
		time.Sleep(1500 * time.Millisecond)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	if b, err := s.Client().MemoryGet(ctx2, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0801, End: 0x0840}); err == nil {
		t.Logf("memory at $0801: % x", b)
	}
	t.Fatalf("the program did not finish in VICE (last read %v, error %v)", last, lastErr)
	return 0
}

func TestVICECrossBadlinesAndSprites(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to compare with a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	for _, pal := range []bool{true, false} {
		cfg := vice.Config{Exe: exe, SoundDevice: "dummy", WarpUntilStart: true, StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
		lineLen := 63
		if !pal {
			cfg.Video, lineLen = vice.NTSC, 65
		}
		// Variants: screen off; screen on (badlines $63 and $6B in the delay);
		// screen on with sprite 0 (DMA from line $65).
		off := crossProgram(0x0B, false, lineLen)
		bad := crossProgram(0x1B, false, lineLen)
		spr := crossProgram(0x1B, true, lineLen)
		mOff, mBad, mSpr := modelTimer(t, off, pal), modelTimer(t, bad, pal), modelTimer(t, spr, pal)
		vOff, vBad, vSpr := viceTimer(t, cfg, off), viceTimer(t, cfg, bad), viceTimer(t, cfg, spr)
		t.Logf("pal=%v model: off %d badlines +%d sprite +%d; VICE: off %d badlines +%d sprite +%d",
			pal, mOff, mBad-mOff, mSpr-mBad, vOff, vBad-vOff, vSpr-vBad)
		if mOff != vOff {
			t.Errorf("pal=%v: the delay loop without stalls takes %d cycles by the timer in the model, %d in VICE", pal, mOff, vOff)
		}
		if mBad-mOff != vBad-vOff {
			t.Errorf("pal=%v: two badlines steal %d cycles in the model, %d in VICE", pal, mBad-mOff, vBad-vOff)
		}
		if mSpr-mBad != vSpr-vBad {
			t.Errorf("pal=%v: a sprite steals %d cycles in the model, %d in VICE", pal, mSpr-mBad, vSpr-vBad)
		}
	}
}
