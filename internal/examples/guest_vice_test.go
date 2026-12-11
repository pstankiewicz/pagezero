package examples_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/examples"
	"pagezero/internal/guest"
	"pagezero/internal/lang/comal"
	"pagezero/internal/machine"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The COMAL example runs in a real VICE the way the IDE runs it: the
// cartridge (the user's own, PAGEZERO_COMAL) is the interpreter, the built
// disk is unit 8, and enter "MAIN" and run are typed once the banner shows.
// The screen must show the output of the program and no error.
func TestComalExampleInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	crt := os.Getenv("PAGEZERO_COMAL")
	if crt == "" {
		t.Skip("PAGEZERO_COMAL is not set")
	}
	m := machine.Default()
	exe, err := exec.LookPath(vice.ExeName(m.ViceBinary))
	if err != nil {
		t.Skipf("%s is not on PATH", m.ViceBinary)
	}
	exe, _ = filepath.Abs(exe)
	e, ok := examples.Get("comal-tables")
	if !ok {
		t.Fatal("no comal-tables example")
	}
	dir := filepath.Join(t.TempDir(), "p")
	if err := examples.Extract(e.ID, dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(e.Main)))
	if err != nil {
		t.Fatal(err)
	}
	img, run, probs := guest.BuildDisk(comal.Guest, "test", []guest.Source{{Path: e.Main, Data: data}}, "")
	if len(probs) > 0 {
		t.Fatalf("disk: %+v", probs)
	}
	d64 := filepath.Join(t.TempDir(), "test.d64")
	if err := os.WriteFile(d64, img, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := vice.Config{
		Exe: exe, Model: m.ViceModelFor(false), SoundDevice: "dummy", Warp: true,
		StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir(),
		Cartridge: vice.Cartridge{Path: crt}, Disk8: d64,
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if seen, err := s.TypeWhenReady(ctx, run.Ready, run.Keys, 30*time.Second); err != nil || !seen {
		t.Fatalf("banner seen %v: %v", seen, err)
	}
	if err := vice.SetWarp(ctx, s.Client(), false); err != nil {
		t.Fatal(err)
	}
	_ = s.Client().Resume(ctx)
	var text string
	for deadline := time.Now().Add(40 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		mem, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0400, End: 0x0400 + 999})
		_ = s.Client().Resume(ctx)
		if err != nil {
			continue
		}
		text = vice.ScreenText(mem)
		if strings.Contains(strings.ToLower(text), "done") {
			break
		}
	}
	t.Logf("screen:\n%s", text)
	low := strings.ToLower(text)
	for _, want := range []string{"table of 2", "5 x 2 = 10", "5 x 3 = 15", "done"} {
		if !strings.Contains(low, want) {
			t.Errorf("screen lacks %q", want)
		}
	}
	if strings.Contains(low, "illegal") || strings.Contains(low, "error") {
		t.Errorf("COMAL reported an error")
	}
}

// The random-numbers example fills the screen with characters from the noise
// of SID voice 3; with the dummy sound device the oscillator must run all the
// same.
func TestRandomNumbersExampleInVICE(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	m := machine.Default()
	exe, err := exec.LookPath(vice.ExeName(m.ViceBinary))
	if err != nil {
		t.Skipf("%s is not on PATH", m.ViceBinary)
	}
	exe, _ = filepath.Abs(exe)
	p := extract(t, "random-numbers")
	opts := build.Options{Settings: defaultSettings(), Compilers: builtin.Compilers(), Trusted: true}
	res, err := build.Build(context.Background(), p, "main", opts)
	if err != nil || !res.OK {
		t.Fatalf("build: %v %+v", err, res)
	}
	cfg := vice.Config{
		Exe: exe, Model: m.ViceModelFor(false), SoundDevice: "dummy",
		StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second, WorkDir: t.TempDir(),
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: res.Output})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	time.Sleep(5 * time.Second)
	mem, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0400, End: 0x0400 + 999})
	_ = s.Client().Resume(ctx)
	if err != nil {
		t.Fatal(err)
	}
	filled := 0
	for _, c := range mem {
		if c != 0x20 {
			filled++
		}
	}
	t.Logf("%d of 1000 cells filled", filled)
	if filled < 100 {
		t.Errorf("only %d of 1000 cells are filled: the noise does not run", filled)
	}
}
