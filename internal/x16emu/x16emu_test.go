package x16emu

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestArgs(t *testing.T) {
	got, err := Args(Config{PRG: "/p/build/main.prg", Run: true, WorkDir: "/p", Mute: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "-prg /p/build/main.prg -run -scale 2 -fsroot /p -sound none"
	if strings.Join(got, " ") != want {
		t.Errorf("%q, want %q", strings.Join(got, " "), want)
	}
	got, _ = Args(Config{PRG: `C:\X16\Game.PRG`, Run: true, Scale: 1, Debug: true, DebugAt: 0x080d, HasAt: true, Warp: true})
	if strings.Join(got, " ") != `-prg C:\X16\Game.PRG -run -scale 1 -debug 080d -warp` {
		t.Errorf("%q", got)
	}
	got, _ = Args(Config{PRG: "/a.prg", Debug: true})
	if strings.Join(got, " ") != "-prg /a.prg -scale 2 -debug" {
		t.Errorf("%q", got)
	}
	for _, bad := range []Config{{}, {PRG: "/a.d64"}, {PRG: "/a.prg", Scale: 5}} {
		if _, err := Args(bad); err == nil {
			t.Errorf("%+v: no error", bad)
		}
	}
}

func TestTailIsBounded(t *testing.T) {
	var tl tail
	big := strings.Repeat("x", 3*tailSize)
	tl.Write([]byte(big))
	tl.Write([]byte("end"))
	if s := tl.String(); len(s) != tailSize || !strings.HasSuffix(s, "end") {
		t.Errorf("%d", len(s))
	}
}

// A fake x16emu (a shell script) receives the options, and Stop ends it.
func TestLaunchFake(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake emulator is a shell script")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "x16emu")
	log := filepath.Join(dir, "args.txt")
	script := "#!/bin/sh\necho \"$@\" > '" + log + "'\nexec sleep 30\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	prg := filepath.Join(dir, "main.prg")
	p, err := Launch(Config{Exe: exe, PRG: prg, Run: true, WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var b []byte
	for time.Now().Before(deadline) {
		if b, _ = os.ReadFile(log); len(b) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(string(b), "-prg "+prg+" -run") {
		t.Errorf("args %q", b)
	}
	Shutdown()
	select {
	case <-p.Exited():
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
	if p.ExitErr() != nil {
		t.Errorf("a stop is no crash: %v", p.ExitErr())
	}
	if _, err := Launch(Config{Exe: "x16emu", PRG: prg}); err == nil {
		t.Error("a relative program was started")
	}
}

// TestRealX16emu starts the real emulator with a tiny program, when
// PAGEZERO_X16_TESTS=1 and x16emu is installed (it needs its rom.bin next
// to it or in its search path; that ROM comes with the user's x16emu and is
// never part of PageZero).
func TestRealX16emu(t *testing.T) {
	if os.Getenv("PAGEZERO_X16_TESTS") != "1" {
		t.Skip("set PAGEZERO_X16_TESTS=1 to run x16emu")
	}
	exe, err := exec.LookPath("x16emu")
	if err != nil {
		t.Skip("x16emu is not installed")
	}
	dir := t.TempDir()
	// 10 SYS 2061: lda #'A' / jsr $FFD2 / rts
	prg := []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0,
		0xa9, 0x41, 0x20, 0xd2, 0xff, 0x60}
	path := filepath.Join(dir, "t.prg")
	if err := os.WriteFile(path, prg, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Launch(Config{Exe: exe, PRG: path, Run: true, WorkDir: dir, Mute: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	select {
	case <-p.Exited():
		t.Fatalf("x16emu ended at once: %v\n%s", p.ExitErr(), p.Output())
	case <-time.After(3 * time.Second):
	}
}

func TestArgsRefusesComma(t *testing.T) {
	if _, err := Args(Config{PRG: "/home/u/my,game/out/a.prg", Run: true}); !errors.Is(err, ErrComma) {
		t.Fatalf("err = %v", err)
	}
}

func TestSafePRG(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "home", "u", "my,game")
	// The comma is only in the project folder: a relative path works.
	got, err := SafePRG(Config{PRG: filepath.Join(root, "out", "a.prg"), WorkDir: root})
	if err != nil || got.PRG != filepath.Join("out", "a.prg") {
		t.Fatalf("got %q, %v", got.PRG, err)
	}
	if _, err := Args(got); err != nil {
		t.Fatal(err)
	}
	// A comma below the work dir, or no work dir, or outside it: refused.
	for _, c := range []Config{
		{PRG: filepath.Join(root, "o,ut", "a.prg"), WorkDir: root},
		{PRG: filepath.Join(root, "out", "a.prg")},
		{PRG: filepath.Join(string(filepath.Separator), "x,y", "a.prg"), WorkDir: root},
	} {
		if _, err := SafePRG(c); !errors.Is(err, ErrComma) {
			t.Errorf("%+v: err = %v", c, err)
		}
	}
	// No comma: untouched.
	c := Config{PRG: filepath.Join(root, "..", "a.prg")}
	c.PRG = "/p/a.prg"
	if got, err := SafePRG(c); err != nil || got.PRG != c.PRG {
		t.Errorf("got %q, %v", got.PRG, err)
	}
}
