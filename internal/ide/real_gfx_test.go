package ide

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pagezero/internal/gfx"
	gfxlive "pagezero/internal/gfx/live"
	"pagezero/internal/gfx/source"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The live-edit tests run a real VICE with a program that holds a sprite
// and a charset, change a pixel in the model, push the patch through the
// controller and read the memory back through the monitor:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealGfx -v
//
// Sound is the dummy device. The graphics are synthetic.

const spriteAt = 0x2000

// gfxProgram is a BASIC stub, a loop and the sprite data from the model.
func gfxProgram(t *testing.T, ss *gfx.SpriteSet) string {
	t.Helper()
	data, err := source.NewSprite(source.ACME, ss.Bytes(gfx.PartData), "sprite", "\n")
	if err != nil {
		t.Fatal(err)
	}
	return `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   inc $d020
loop    jmp loop
* = $2000
` + data
}

func readMem(t *testing.T, addr uint16, n int) []byte {
	t.Helper()
	s := vice.Active()
	if s == nil {
		t.Fatal("no active session")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: addr, End: addr + uint16(n) - 1})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// waitByte polls the emulator memory until the byte has the value.
func waitByte(t *testing.T, ctl *Controller, addr uint16, want byte) {
	t.Helper()
	deadline := time.Now().Add(40 * time.Second)
	var got byte
	for time.Now().Before(deadline) {
		if err := ctl.MemoryError(); err != nil {
			t.Fatal(err)
		}
		got = readMem(t, addr, 1)[0]
		if got == want {
			return
		}
		// Every read halts the emulation for a moment; polling fast keeps
		// a starting machine from ever booting.
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("byte at $%04X is %#02x, want %#02x; $0801: % x; $080d: % x; screen: % x; border %x", addr, got, want, readMem(t, 0x0801, 12), readMem(t, 0x080d, 6), readMem(t, 0x0400, 40), readMem(t, 0xD020, 1))
}

// The character ROM is found in the data directory of the installed VICE.
func TestRealGfxCharROMFromInstall(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	rom, err := FindCharROM(exe)
	if err != nil {
		t.Fatalf("%s: %v", exe, err)
	}
	if len(rom) != CharROMSize {
		t.Fatalf("%d bytes", len(rom))
	}
}

func TestRealGfxLiveEdit(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	for _, debug := range []bool{false, true} {
		name := "run"
		if debug {
			name = "debug"
		}
		t.Run(name, func(t *testing.T) {
			ss := gfx.NewSpriteSet(1)
			ss.Begin()
			if err := ss.Sprite(0).Set(0, 0, 1); err != nil {
				t.Fatal(err)
			}
			ss.End()
			ss.ClearChanges()

			src := gfxProgram(t, ss)
			if !strings.Contains(src, "sprite") {
				t.Fatal("no data in the program")
			}
			toml := "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n"
			r := newRealDebug(t, map[string]string{"main.asm": src}, toml)
			if debug {
				// Line 5 is "loop jmp loop".
				if !r.ctl.ToggleBreakpoint("main.asm", 5) {
					t.Fatal("breakpoint not set")
				}
			}
			if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true, Debug: debug}); err != nil {
				t.Fatal(err)
			}
			if debug {
				r.waitStop("the loop", 0)
			} else {
				deadline := time.Now().Add(60 * time.Second)
				for r.ctl.Status().Kind != KindRunning || r.ctl.Status().Busy {
					if time.Now().After(deadline) {
						t.Fatalf("not running: %+v", r.ctl.Status())
					}
					time.Sleep(10 * time.Millisecond)
				}
			}

			// The program starts with the model's bytes (the PRG is loaded
			// a moment after the monitor comes up).
			// Reading the memory while VICE boots and injects the PRG keeps
			// the autostart from finishing, so give it time first.
			if !debug {
				time.Sleep(6 * time.Second)
			}
			waitByte(t, r.ctl, spriteAt, 0x80)

			// Edit a pixel in the model and push the patch.
			ss.Begin()
			if err := ss.Sprite(0).Set(1, 0, 1); err != nil {
				t.Fatal(err)
			}
			ss.End()
			ws := gfxlive.NewMap(spriteAt, true).Writes(ss.TakeChanges())
			if len(ws) == 0 {
				t.Fatal("the edit produced no memory write")
			}
			for _, w := range ws {
				if err := r.ctl.WriteMemory(w.Addr, w.Data); err != nil {
					t.Fatal(err)
				}
			}
			waitByte(t, r.ctl, spriteAt, 0xC0)
			if got := readMem(t, spriteAt+1, 2); got[0] != 0 || got[1] != 0 {
				t.Fatalf("neighbour bytes changed: % x", got)
			}
		})
	}
}
