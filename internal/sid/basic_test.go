package sid

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/vicerom"
)

// basicProgram is a BASIC tune: `10 SYS 2064` and the machine code at $0810.
func basicProgram(code []byte) sidFile {
	line := []byte{0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00}
	for len(line) < 0x0810-0x0801 {
		line = append(line, 0)
	}
	return sidFile{magic: "RSID", load: 0x0801, init: 0x0801, flags: 2, data: cat(line, code)}
}

// fakeROMs are two synthetic images, not C64 ROMs: the "KERNAL" boots like
// the real one does as far as the engine can tell (it writes READY. on the
// screen, waits for a key in the buffer) and "RUN" jumps to the machine code
// of the tune at $0810.
func fakeROMs() *ROMs {
	k := make([]byte, 0x2000)
	text := []byte{18, 5, 1, 4, 25, 46}
	code := cat(
		sei(), ldx(0xFF), []byte{0x9A}, // TXS
		[]byte{0xA0, 0x00},       // LDY #0
		[]byte{0xB9, 0x1E, 0xE0}, // LDA text,Y   (text is at $E01E)
		[]byte{0x99, 0x00, 0x04}, // STA $0400,Y
		[]byte{0xC8},             // INY
		[]byte{0xC0, 0x06},       // CPY #6
		[]byte{0xD0, 0xF5},       // BNE loop
		ldaZP(0xC6),
		[]byte{0xF0, 0xFC}, // BEQ wait
		jmp(0x0810),
	)
	copy(k, code)
	if len(code) > 0x1E {
		panic("fake KERNAL code overlaps its text")
	}
	copy(k[0x1E:], text)
	k[0x1FFC], k[0x1FFD] = 0x00, 0xE0
	return &ROMs{Basic: make([]byte, 0x2000), Kernal: k}
}

func TestBASICTuneNeedsTheROMs(t *testing.T) {
	f := basicProgram(cat(rts()))
	tune, err := Parse(f.bytes())
	if err != nil || !tune.BASIC {
		t.Fatalf("parse: %v %v", tune, err)
	}
	if _, err := NewEngine(tune, Config{}); !errors.Is(err, ErrNoBASICROM) {
		t.Errorf("no ROMs: %v", err)
	}
	if _, err := NewEngine(tune, Config{ROMs: &ROMs{Basic: make([]byte, 10), Kernal: make([]byte, 0x2000)}}); !errors.Is(err, ErrNoBASICROM) {
		t.Errorf("short BASIC image: %v", err)
	}
}

func TestLoadROMsFindsAndRefuses(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "share", "vice", "C64")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "bin", "x64sc")
	if _, err := LoadROMs(exe); !errors.Is(err, ErrNoBASICROM) {
		t.Errorf("nothing there: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "basic-901226-01.bin"), make([]byte, 0x2000), 0o644)
	if _, err := LoadROMs(exe); !errors.Is(err, ErrNoBASICROM) {
		t.Errorf("KERNAL missing: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "kernal-901227-03.bin"), make([]byte, 0x2000), 0o644)
	r, err := LoadROMs(exe)
	if err != nil || !r.valid() {
		t.Errorf("both there: %v", err)
	}
}

// The plumbing, with synthetic images: the boot runs without sound, frame 0
// starts at a frame boundary with the program in memory and RUN typed.
func TestBASICTuneStartsAfterTheBoot(t *testing.T) {
	code := cat(
		ldaAbs(0x030C), sta(0xD402), // the song number minus one
		lda(0x0F), sta(0xD418),
		jmp(0x0810+11), // idle: the address of this JMP
	)
	f := basicProgram(code)
	f.songs, f.start = 3, 1
	factory, chips := fakeFactory()
	e, err := NewEngine(mustParse(t, f), Config{NewChip: factory, ROMs: fakeROMs()})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Start(3); err != nil {
		t.Fatal(err)
	}
	if e.base%palFrame != 0 || e.base == 0 {
		t.Errorf("frame 0 starts at cycle %d, want a frame boundary after the boot", e.base)
	}
	c := (*chips)[0]
	if c.cycle != 0 {
		t.Errorf("the chip ran %d cycles during the boot, want none", c.cycle)
	}
	runFrames(t, e, 2)
	if w := c.writesTo(2); len(w) != 1 || w[0].Val != 2 {
		t.Errorf("writes of the song number: %+v, want one with 2", w)
	}
	if w := c.writesTo(0x18); len(w) != 1 || w[0].Val != 0x0F {
		t.Errorf("volume writes %+v", w)
	}
	if c.cycle < 2*palFrame-20 || c.cycle > 2*palFrame+20 {
		t.Errorf("the chip is at cycle %d after 2 frames", c.cycle)
	}
	// A restart boots again and starts the same way.
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 1)
	if w := (*chips)[0].writesTo(2); len(w) != 1 || w[0].Val != 0 {
		t.Errorf("after a restart: %+v", w)
	}
}

func TestBASICBootFailures(t *testing.T) {
	// A KERNAL that never shows READY.
	r := fakeROMs()
	r.Kernal[0x1E] = 0
	f := basicProgram(cat(rts()))
	e, _ := newTestEngineROMs(t, f, r)
	if err := e.Start(1); !errors.Is(err, ErrBASICStart) {
		t.Errorf("no READY: %v", err)
	}
	// A BASIC tune that does not load at $0801.
	f = basicProgram(cat(rts()))
	f.load = 0x0900
	e, _ = newTestEngineROMs(t, f, fakeROMs())
	if err := e.Start(1); !errors.Is(err, ErrBASICStart) {
		t.Errorf("wrong load address: %v", err)
	}
	// A KERNAL that jams.
	r = fakeROMs()
	r.Kernal[0] = 0x02
	e, _ = newTestEngineROMs(t, basicProgram(cat(rts())), r)
	if err := e.Start(1); !errors.Is(err, ErrBASICStart) {
		t.Errorf("jam: %v", err)
	}
}

func newTestEngineROMs(t *testing.T, f sidFile, r *ROMs) (*Engine, *[]*fakeChip) {
	t.Helper()
	factory, chips := fakeFactory()
	e, err := NewEngine(mustParse(t, f), Config{NewChip: factory, ROMs: r})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e, chips
}

func TestErrorTextIsLocalized(t *testing.T) {
	en, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{ErrNoBASICROM, ErrBASICStart, &JamError{PC: 0x1234, Frame: 7}, ErrNoChip} {
		a, b := ErrorText(en, err), ErrorText(pl, err)
		if a == "" || b == "" || a == b || a == err.Error() {
			t.Errorf("%v: en %q pl %q", err, a, b)
		}
	}
	if got := ErrorText(en, &JamError{PC: 0x1234, Frame: 7}); got != "The tune stopped the processor at $1234 in frame 7." {
		t.Errorf("jam text %q", got)
	}
	if got := ErrorText(en, errors.New("other")); got != "other" {
		t.Errorf("unknown error shown as %q", got)
	}
	if ErrorText(en, nil) != "" {
		t.Error("nil error has text")
	}
}

// With the user's own VICE the real KERNAL and BASIC run the tune: a program
// with `10 SYS 2064` and a routine that writes the SID. It skips when VICE is
// not installed or PAGEZERO_VICE_TESTS is not set:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/sid -run RealROMs -v
func TestRealROMsRunABASICTune(t *testing.T) {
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
	// The routine: song number to $D402 (the accumulator of SYS), volume,
	// frequency and gate; then it returns to BASIC, which ends the program
	// and waits at READY.
	code := cat(
		[]byte{0x8D, 0x02, 0xD4}, // STA $D402 (A is $030C)
		lda(0x0F), sta(0xD418),
		lda(0x45), sta(0xD400), lda(0x1D), sta(0xD401),
		lda(0xF0), sta(0xD406),
		lda(0x21), sta(0xD404),
		rts(),
	)
	f := basicProgram(code)
	f.songs = 4
	for _, pal := range []bool{true, false} {
		cfg := Config{ROMs: roms, Video: VideoPAL}
		if !pal {
			cfg.Video = VideoNTSC
		}
		factory, chips := fakeFactory()
		cfg.NewChip = factory
		e, err := NewEngine(mustParse(t, f), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Start(3); err != nil {
			e.Close()
			t.Fatalf("pal=%v: %v", pal, err)
		}
		runFrames(t, e, 150) // BASIC takes about a second to RUN
		c := (*chips)[0]
		if w := c.writesTo(2); len(w) != 1 || w[0].Val != 2 {
			t.Errorf("pal=%v: song number writes %+v", pal, w)
		}
		if c.regs[0x04] != 0x21 || c.regs[0x18] != 0x0F {
			t.Errorf("pal=%v: control %02X volume %02X", pal, c.regs[4], c.regs[0x18])
		}
		if e.m.ram[0x02A6] != map[bool]byte{true: 1, false: 0}[pal] {
			t.Errorf("pal=%v: the KERNAL detected the wrong video standard", pal)
		}
		e.Close()
	}
}
