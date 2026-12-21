package templates_test

// Opt-in test: builds both X16 templates with PageZero's build and runs the
// PRGs in the real x16emu. Needs PAGEZERO_X16_TESTS=1 and x16emu (r49 or
// later, with its rom.bin next to it) in PATH:
//
//	PAGEZERO_X16_TESTS=1 go test ./internal/templates -run RealX16 -v
//
// x16emu opens its window for a few seconds. -echo prints the KERNAL's output
// to stdout, which shows that BASIC booted, loaded the PRG from -prg and ran
// it: the machine code template returns to BASIC (another READY.), the BASIC
// one keeps running (and prints its ball).

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pagezero/internal/x16emu"
)

func x16Exe(t *testing.T) string {
	t.Helper()
	if os.Getenv("PAGEZERO_X16_TESTS") != "1" {
		t.Skip("set PAGEZERO_X16_TESTS=1 to run x16emu")
	}
	exe, err := exec.LookPath("x16emu")
	if err != nil {
		t.Skip("x16emu is not installed")
	}
	return exe
}

// echoRun runs x16emu with args for five seconds and returns what it printed.
func echoRun(t *testing.T, exe string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, append(args, "-echo")...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 2 * time.Second
	_ = cmd.Run() // killed by the timeout: x16emu has no way to quit by itself
	return out.String()
}

func TestRealX16Templates(t *testing.T) {
	exe := x16Exe(t)
	for _, id := range []string{"x16-asm", "x16-basic"} {
		t.Run(id, func(t *testing.T) {
			res, _ := buildTemplate(t, id)
			args, err := x16emu.Args(x16emu.Config{Exe: exe, PRG: res.Output, Run: true, Mute: true, Warp: true})
			if err != nil {
				t.Fatal(err)
			}
			out := echoRun(t, exe, args...)
			if !strings.Contains(out, "COMMANDER X16 BASIC V2") {
				t.Fatalf("no BASIC banner:\n%s", out)
			}
			for _, bad := range []string{"ERROR", "?SYNTAX", "FILE NOT FOUND"} {
				if strings.Contains(out, bad) {
					t.Errorf("%q in the output:\n%s", bad, out)
				}
			}
			ready := strings.Count(out, "READY.")
			switch id {
			case "x16-asm":
				// the boot, the load, and the return of the program
				if ready != 3 {
					t.Errorf("%d READY., want 3:\n%s", ready, out)
				}
			case "x16-basic":
				if ready != 2 || !strings.Contains(out, "O O O") {
					t.Errorf("%d READY., no ball:\n%s", ready, out)
				}
			}
		})
	}
}

// -debug <addr> is accepted and stops the program at the breakpoint: it
// never returns to BASIC.
func TestRealX16Debug(t *testing.T) {
	exe := x16Exe(t)
	res, _ := buildTemplate(t, "x16-asm")
	start, ok := res.Debug.Lookup("start")
	if !ok {
		t.Fatal("no label start")
	}
	args, err := x16emu.Args(x16emu.Config{Exe: exe, PRG: res.Output, Run: true, Mute: true, Warp: true,
		Debug: true, DebugAt: uint16(start.Addr), HasAt: true})
	if err != nil {
		t.Fatal(err)
	}
	out := echoRun(t, exe, args...)
	if n := strings.Count(out, "READY."); n != 2 {
		t.Errorf("%d READY., want 2 (stopped before the program ends):\n%s", n, out)
	}
}
