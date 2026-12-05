package sid

import (
	"bytes"
	"context"
	"fmt"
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

// crossPad is the number of NOPs after the delay loop.
var crossPad = 12

// spriteCfg is the sprites of a variant: the enable mask, the Y expansion
// mask and the Y of each sprite.
type spriteCfg struct {
	mask, yexp byte
	y          [8]byte
}

// crossProgram builds the PRG. d011 is the value written to $D011. The delay
// is 14 raster lines of the video standard and a little over, so that it ends
// in the middle of a line (cycle 30 or so), clear of the sprite fetches at the
// start of a line and from cycle 55 on.
func crossProgram(d011 byte, sp spriteCfg, lineLen int) []byte {
	var spr []byte
	for n := 0; n < 8; n++ {
		if sp.mask>>n&1 != 0 {
			spr = cat(spr, lda(sp.y[n]), sta(0xD001+uint16(2*n)))
		}
	}
	spr = cat(spr, lda(sp.yexp), sta(0xD017), lda(sp.mask), sta(0xD015))
	waitLine := func(line byte) []byte {
		// loop: LDA $D012 : CMP #line : BNE loop
		return []byte{0xAD, 0x12, 0xD0, 0xC9, line, 0xD0, 0xF9}
	}
	// DEX BNE is 5 cycles a pass.
	iter := lineLen * 14 / 5
	pad := bytes.Repeat([]byte{0xEA}, crossPad) // 2 cycles each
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
		pad,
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
func modelTimer(t *testing.T, prg []byte, pal bool, shift uint64) int {
	t.Helper()
	tm, clock, mains := machine.C64.PAL, uint64(palClockHz), uint64(50)
	if !pal {
		tm, clock, mains = machine.C64.NTSC, ntscClockHz, 60
	}
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, clock, mains)
	copy(m.ram[0x0801:], prg[2:])
	m.cpu.PC = 0x0810
	m.cpu.Cycles = 12345 + shift // an arbitrary start inside a frame
	for i := 0; i < 5_000_000 && m.ram[0xC002] != 0x55; i++ {
		m.sync()
		m.cpu.Step()
	}
	if m.ram[0xC002] != 0x55 {
		t.Fatal("the program did not finish in the model")
	}
	return 0xFFFF - (int(m.ram[0xC001])<<8 | int(m.ram[0xC000]))
}

// robustPad finds a delay whose end is clear of every edge of a stall for any
// phase of the start: the program waits for a raster line with a 9-cycle loop,
// so it leaves the loop 0 to 8 cycles after the start of the line, and where
// exactly depends on when VICE booted. A pad is robust when the model gives
// the same timer for all nine phases (otherwise the comparison with VICE would
// depend on an accident).
func robustPad(t *testing.T, d011 byte, sp spriteCfg, lineLen int, pal bool) int {
	t.Helper()
	defer func(old int) { crossPad = old }(crossPad)
	for pad := 8; pad <= 20; pad++ {
		crossPad = pad
		prg := crossProgram(d011, sp, lineLen)
		first := modelTimer(t, prg, pal, 0)
		ok := true
		for shift := uint64(1); shift < 9 && ok; shift++ {
			ok = modelTimer(t, prg, pal, shift) == first
		}
		if ok {
			return pad
		}
	}
	t.Fatalf("no delay length ends clear of the stalls (sprites %+v)", sp)
	return 0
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
	same := func(y byte) [8]byte { return [8]byte{y, y, y, y, y, y, y, y} }
	type variant struct {
		name string
		d011 byte
		sp   spriteCfg
	}
	variants := []variant{
		{"screen off", 0x0B, spriteCfg{}},
		{"two badlines", 0x1B, spriteCfg{}},
	}
	for n := 0; n < 8; n++ {
		variants = append(variants, variant{fmt.Sprintf("sprite %d", n), 0x0B, spriteCfg{mask: 1 << n, y: same(0x65)}})
	}
	variants = append(variants,
		variant{"sprites 0 and 1", 0x0B, spriteCfg{mask: 0x03, y: same(0x65)}},
		variant{"sprites 2 and 3", 0x0B, spriteCfg{mask: 0x0C, y: same(0x65)}},
		variant{"sprites 0, 2, 4, 6", 0x0B, spriteCfg{mask: 0x55, y: same(0x65)}},
		variant{"sprites 3 to 7", 0x0B, spriteCfg{mask: 0xF8, y: same(0x65)}},
		variant{"all eight", 0x0B, spriteCfg{mask: 0xFF, y: same(0x65)}},
		variant{"all eight, Y expanded", 0x0B, spriteCfg{mask: 0xFF, yexp: 0xFF, y: same(0x65)}},
		variant{"sprites 0 and 5 expanded, others not", 0x0B, spriteCfg{mask: 0x21, yexp: 0x21, y: same(0x65)}},
		variant{"eight sprites at different lines", 0x0B, spriteCfg{mask: 0xFF, y: [8]byte{0x61, 0x62, 0x64, 0x66, 0x67, 0x68, 0x6A, 0x6B}}},
		variant{"all eight on badlines", 0x1B, spriteCfg{mask: 0xFF, y: same(0x62)}},
		variant{"sprites 1 and 6 on a badline", 0x1B, spriteCfg{mask: 0x42, y: same(0x63)}},
	)
	for _, pal := range []bool{true, false} {
		cfg := vice.Config{Exe: exe, SoundDevice: "dummy", WarpUntilStart: true, StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
		lineLen := 63
		if !pal {
			cfg.Video, lineLen = vice.NTSC, 65
		}
		for _, v := range variants {
			crossPad = robustPad(t, v.d011, v.sp, lineLen, pal)
			prg := crossProgram(v.d011, v.sp, lineLen)
			m, vi := modelTimer(t, prg, pal, 0), viceTimer(t, cfg, prg)
			t.Logf("pal=%-5v %-40s delay %2d NOPs: model %d VICE %d", pal, v.name, crossPad, m, vi)
			if m != vi {
				t.Errorf("pal=%v %s: the timer reads %d in the model and %d in VICE", pal, v.name, m, vi)
			}
		}
	}
}
