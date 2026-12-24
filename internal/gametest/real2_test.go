package gametest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/vice"
)

func TestRealTypeAndPins(t *testing.T) {
	d, done := realSession(t)
	defer done()
	ctx := context.Background()
	tst, err := Parse([]byte("[[input]]\nframe = 3\ntype = \"ab\"\n\n[[assert]]\nframe = 6\nmem = \"$c6\"\neq = \"2\"\n\n[[assert]]\nframe = 6\nmem = \"$0277\"\neq = \"$61 $62\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Play(ctx, d, tst, 0); !r.OK() {
		t.Fatalf("%+v", r)
	}
	// the pins read idle (nothing is pressed in VICE) and the direction
	// registers are as they were
	j1, j2, err := d.Pins(ctx)
	if err != nil || j1 != 0 || j2 != 0 {
		t.Fatalf("pins %x %x %v", j1, j2, err)
	}
	ddr, _ := d.Read(ctx, 0xDC02, 2)
	if ddr[0] != 0xFF || ddr[1] != 0x00 {
		t.Fatalf("direction registers %x", ddr)
	}
}

// basicPRG builds a tokenised BASIC program at $0801 from (line, bytes) pairs.
func basicPRG(lines map[int][]byte, order []int) []byte {
	out := []byte{0x01, 0x08}
	addr := 0x0801
	for _, n := range order {
		body := lines[n]
		next := addr + 4 + len(body) + 1
		out = append(out, byte(next), byte(next>>8), byte(n), byte(n>>8))
		out = append(out, body...)
		out = append(out, 0)
		addr = next
	}
	return append(out, 0, 0)
}

// A pure BASIC program is loaded as LOAD does and started with RUN.
func TestRealBootBasic(t *testing.T) {
	d, done := realBasicSession(t, basicPRG(map[int][]byte{
		10: {0x97, '2', ',', '7'},
		20: {0x99, '"', 'H', 'I', ' ', 'T', 'H', 'E', 'R', 'E', '"'},
		30: {0x89, '3', '0'},
	}, []int{10, 20, 30}))
	defer done()
	ctx := context.Background()
	tst, err := Parse([]byte("entry = \"basic\"\n[[assert]]\nframe = 0\nmem = \"$0400\"\neq = \"$20\"\n" +
		"[[assert]]\nframe = 120\nmem = \"$02\"\neq = \"7\"\n[[assert]]\nframe = 120\nscreen = \"hi there\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Play(ctx, d, tst, 0); !r.OK() {
		t.Fatalf("%+v", r)
	}
}

// realBasicSession starts VICE and boots prg as a BASIC program, stopped at frame 0.
func realBasicSession(t *testing.T, prg []byte) (*Driver, func()) {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second,
		WorkDir: t.TempDir(), Warp: true, Mute: true}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	stop := func() { cancel(); _ = s.Stop() }
	d, err := NewDriver(ctx, s.Client())
	if err != nil {
		stop()
		t.Fatal(err)
	}
	if err := d.BootBasic(ctx, prg); err != nil {
		stop()
		t.Fatal(err)
	}
	return d, stop
}
