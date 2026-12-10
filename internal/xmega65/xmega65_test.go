package xmega65

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestArgs(t *testing.T) {
	got, err := Args(Config{PRG: "/p/main.prg", ROM: "/r/MEGA65.ROM", Mute: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "-besure -fastboot -rom /r/MEGA65.ROM -prg /p/main.prg -nosound"
	if strings.Join(got, " ") != want {
		t.Errorf("args %q, want %q", strings.Join(got, " "), want)
	}
	// No ROM: Xemu's built-in Open-ROMs.
	got, err = Args(Config{PRG: "/p/main.prg"})
	if want := "-besure -fastboot -useinitrom -prg /p/main.prg"; err != nil || strings.Join(got, " ") != want {
		t.Errorf("args %q, want %q (%v)", strings.Join(got, " "), want, err)
	}
	for _, c := range []Config{{PRG: "", ROM: "/r"}, {PRG: "/p/x.d81", ROM: "/r"}} {
		if _, err := Args(c); err == nil {
			t.Errorf("%+v: no error", c)
		}
	}
	if _, err := Launch(Config{Exe: "xmega65", PRG: "/p/x.prg", ROM: "/r"}); err == nil {
		t.Error("relative exe accepted")
	}
}

func TestTailIsBounded(t *testing.T) {
	var tl tail
	chunk := strings.Repeat("x", 1000)
	for range 100 {
		_, _ = tl.Write([]byte(chunk))
	}
	_, _ = tl.Write([]byte("END"))
	if s := tl.String(); len(s) != tailSize || !strings.HasSuffix(s, "END") {
		t.Errorf("tail %d bytes", len(s))
	}
}

// A fake xmega65 (a shell script) gets the options, prints them and runs
// until Stop.
func TestLaunchFake(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake emulator is a shell script")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "xmega65")
	script := "#!/bin/sh\necho \"ARGS $*\"\nwhile true; do sleep 1; done\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := Launch(Config{Exe: exe, PRG: filepath.Join(dir, "a.prg"), ROM: filepath.Join(dir, "MEGA65.ROM"), WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(p.Output(), "-prg") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(p.Output(), "ARGS -besure -fastboot -rom "+filepath.Join(dir, "MEGA65.ROM")) {
		t.Errorf("output %q", p.Output())
	}
	_ = p.Stop()
	select {
	case <-p.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("not stopped")
	}
	if p.ExitErr() != nil {
		t.Errorf("exit error after Stop: %v", p.ExitErr())
	}
	Shutdown() // nothing left
}

// TestRealXmega65 starts the real emulator headless with a ROM and a
// program and stops it. It needs PAGEZERO_MEGA65_TESTS=1, xmega65 (on PATH
// or in PAGEZERO_XMEGA65) and a ROM in PAGEZERO_MEGA65_ROM (MEGA65.ROM, or
// the free Open-ROMs mega65.rom). Xemu's settings go to a temporary folder
// (XEMU_PREF_DIR), never to the user's.
func TestRealXmega65(t *testing.T) {
	if os.Getenv("PAGEZERO_MEGA65_TESTS") != "1" {
		t.Skip("set PAGEZERO_MEGA65_TESTS=1")
	}
	exe := os.Getenv("PAGEZERO_XMEGA65")
	if exe == "" {
		exe, _ = exec.LookPath("xmega65")
	}
	rom := os.Getenv("PAGEZERO_MEGA65_ROM")
	if exe == "" || rom == "" {
		t.Skip("no xmega65 or no PAGEZERO_MEGA65_ROM")
	}
	dir := t.TempDir()
	t.Setenv("XEMU_PREF_DIR", filepath.Join(dir, "pref"))
	if err := os.MkdirAll(filepath.Join(dir, "pref"), 0o755); err != nil {
		t.Fatal(err)
	}
	sd := filepath.Join(dir, "sd")
	if err := os.MkdirAll(sd, 0o755); err != nil {
		t.Fatal(err)
	}
	// 10 PRINT "HI": a C64-mode program, which a free ROM runs too.
	prg := []byte{0x01, 0x08, 0x0a, 0x08, 0x0a, 0x00, 0x99, 0x22, 0x48, 0x49, 0x22, 0x00, 0x00, 0x00}
	path := filepath.Join(dir, "hi.prg")
	if err := os.WriteFile(path, prg, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Launch(Config{Exe: exe, PRG: path, ROM: rom, WorkDir: dir, Mute: true,
		Extra: []string{"-headless", "-sleepless", "-virtsd", "-sdimg", sd}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Stop() }()
	// xmega65 ends at once on an option it does not know ("Command line
	// error"); still running after a few seconds means it took ours.
	select {
	case <-p.Exited():
		t.Fatalf("xmega65 ended: %v\n%s", p.ExitErr(), p.Output())
	case <-time.After(4 * time.Second):
	}
	if strings.Contains(p.Output(), "Command line error") {
		t.Fatalf("options refused:\n%s", p.Output())
	}
	_ = p.Stop()
	<-p.Exited()
}
