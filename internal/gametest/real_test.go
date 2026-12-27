package gametest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
	"pagezero/internal/zpasm"
)

// miniGame moves a marker with joystick 2 (left/right), counts fire presses
// per frame as score, once per frame at raster line $80. The KERNAL IRQ
// keeps running, so the keyboard scan overwrites CIA 1 port A every jiffy.
const miniGame = `* = $0801
!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
lda #20
sta $02
lda #0
sta $03
frame
lda $d012
cmp #$80
bne frame
lda $dc00
tax
and #4
bne notleft
dec $02
notleft
txa
and #8
bne notright
inc $02
notright
txa
and #16
bne notfire
inc $03
notfire
lda #$40
sta $0400
lda $03
clc
adc #$30
sta $0428
wait
lda $d012
cmp #$80
beq wait
jmp frame
`

// realSession builds the mini game and starts it in VICE, stopped at frame 0.
func realSession(t *testing.T) (*Driver, func()) {
	t.Helper()
	return realSessionSrc(t, miniGame)
}

// realSessionSrc is [realSession] for another program.
func realSessionSrc(t *testing.T, src string) (*Driver, func()) {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	r := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "g.asm", Files: zpasm.MapSource{"g.asm": src}})
	if !r.OK() {
		t.Fatal(r.Diagnostics)
	}
	dir := t.TempDir()
	prg := filepath.Join(dir, "game.prg")
	if err := os.WriteFile(prg, r.PRG(), 0o600); err != nil {
		t.Fatal(err)
	}
	entry, err := Entry(r.PRG())
	if err != nil {
		t.Fatal(err)
	}
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second,
		WorkDir: dir, InjectPRG: true, WarpUntilStart: true, Warp: true, Mute: true}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	d, err := NewDriver(ctx, s.Client())
	if err != nil {
		cancel()
		_ = s.Stop()
		t.Fatal(err)
	}
	if err := d.Boot(ctx, r.PRG(), entry); err != nil {
		cancel()
		_ = s.Stop()
		t.Fatal(err)
	}
	return d, func() { cancel(); _ = s.Stop() }
}

const handWritten = `
[[input]]
frame = 5
joy2 = "left"

[[input]]
frame = 15
joy2 = "right+fire"

[[input]]
frame = 20
joy2 = "none"

[[assert]]
frame = 4
mem = "$02"
eq = "20"

[[assert]]
frame = 25
mem = "$02"
eq = "15 5"

[[assert]]
frame = 25
mem = "$0400"
eq = "$40"
`

func TestRealReplayHandWritten(t *testing.T) {
	d, done := realSession(t)
	defer done()
	tst, err := Parse([]byte(handWritten))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	r := Play(context.Background(), d, tst, 0)
	t.Logf("replayed %d frames in %v", r.Frames, time.Since(start))
	if !r.OK() {
		t.Fatalf("%+v", r)
	}
}

// A failing assertion reports the frame and the difference.
func TestRealReplayReportsFailure(t *testing.T) {
	d, done := realSession(t)
	defer done()
	tst, _ := Parse([]byte(handWritten))
	tst.Asserts[1].Eq = "16 5"
	r := Play(context.Background(), d, tst, 0)
	if r.Err != nil || len(r.Failures) != 1 || r.Failures[0].Frame != 25 {
		t.Fatalf("%+v", r)
	}
	t.Logf("%+v", r.Failures[0])
}

// scripted is the user: it holds the joystick and the pins the recorder reads.
type scripted struct {
	*Driver
	script map[int]byte
	frame  int
	xs     []byte
}

func (s *scripted) state() byte {
	var m byte
	for f := 0; f <= s.frame; f++ {
		if v, ok := s.script[f]; ok {
			m = v
		}
	}
	return m
}

func (s *scripted) NextFrame(ctx context.Context) error {
	if err := s.Driver.SetJoy(ctx, 2, s.state()); err != nil {
		return err
	}
	b, _ := s.Driver.Read(ctx, 2, 1)
	s.xs = append(s.xs, b[0])
	s.frame++
	return s.Driver.NextFrame(ctx)
}

func (s *scripted) Pins(context.Context) (byte, byte, error) { return 0, s.state(), nil }

func TestRealRecordReplayRoundTrip(t *testing.T) {
	script := map[int]byte{3: Left, 12: Right | Fire, 30: 0, 40: Left, 44: 0}
	d, done := realSession(t)
	stop := make(chan struct{})
	s := &scripted{Driver: d, script: script}
	start := time.Now()
	rec, err := Record(context.Background(), &stopFrame{s, stop, 50}, RecordOptions{Stop: stop})
	if err != nil {
		done()
		t.Fatal(err)
	}
	t.Logf("recorded %d frames in %v", rec.Frames, time.Since(start))
	t.Logf("%x", s.xs)
	mem, _ := d.Read(context.Background(), 2, 2)
	done()
	if rec.Frames != 50 {
		t.Fatalf("frames %d", rec.Frames)
	}
	// 4 joystick changes were recorded at the frames they began
	var got []int
	for _, in := range rec.Inputs {
		got = append(got, in.Frame)
	}
	if len(got) != 5 || got[0] != 3 || got[1] != 12 || got[2] != 30 || got[3] != 40 || got[4] != 44 {
		t.Fatalf("recorded frames %v", got)
	}
	rec.Asserts = []Assert{{Frame: 50, Mem: "$02", Eq: hexBytes(mem)}}
	// replay twice: same result both times
	for i := 0; i < 2; i++ {
		d2, done2 := realSession(t)
		r := Play(context.Background(), d2, rec, 0)
		done2()
		if !r.OK() {
			t.Fatalf("replay %d: %+v", i, r)
		}
	}
}

type stopFrame struct {
	*scripted
	stop  chan struct{}
	limit int
}

func (s *stopFrame) NextFrame(ctx context.Context) error {
	err := s.scripted.NextFrame(ctx)
	if s.frame >= s.limit {
		close(s.stop)
	}
	return err
}

// bankedGame banks the I/O area out ($01 = $34) with the interrupts off.
const bankedGame = `* = $0801
!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
sei
lda #$34
sta $01
loop
inc $02
jmp loop
`

// The joystick must not change the RAM under $DC00-$DC03 when the program
// has banked the I/O area out.
func TestRealJoyKeepsRAMUnderIO(t *testing.T) {
	d, done := realSessionSrc(t, bankedGame)
	defer done()
	ctx := context.Background()
	ram, err := d.bankID(ctx, "ram")
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0xE5, 0xAD, 0xCB, 0x03}
	if err := d.c.MemorySet(ctx, binmon.MemMain, ram, 0xDC00, want, false); err != nil {
		t.Fatal(err)
	}
	for _, st := range []byte{Left, Left, 0, 0} {
		if err := d.SetJoy(ctx, 2, st); err != nil {
			t.Fatal(err)
		}
		if err := d.NextFrame(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got, err := d.ReadBank(ctx, "ram", 0xDC00, 4)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("RAM under $DC00 = % x, want % x", got, want)
	}
}
