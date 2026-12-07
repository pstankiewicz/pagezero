package ui

import (
	"context"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/tutorial"
	"pagezero/internal/vice"
)

// TestRealVICETutorials plays both tutorials from the first step to the last
// in a real VICE: it types each solution, builds, runs and debugs through
// the commands of the menu, and waits for the goals of the steps to be met
// by the real events, including the byte read from the running machine
// (mem goals) and the stop at a breakpoint. It opens emulator windows, so it
// runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ui/ -run RealVICETutorials -v
//
// Sound is the dummy device, as in every test that starts VICE.
func TestRealVICETutorials(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"basic", "asm"} {
		t.Run(id, func(t *testing.T) { playTutorial(t, exe, id) })
	}
}

func playTutorial(t *testing.T, exe, id string) {
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.Vice["c64"] = exe
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (ide.Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		return vice.Launch(ctx, cfg, prog)
	}
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Deps: &deps}, func() {})
	defer h.s.ctl.Shutdown()
	h.frame()
	h.waitLoaded()

	dir := filepath.Join(t.TempDir(), "tut")
	h.s.beginTutorial(id, dir)
	r := h.s.tut.run
	if r == nil {
		t.Fatalf("not started: %q", h.s.status)
	}
	h.waitFor("the tutorial file", func() bool {
		return h.s.doc != nil && strings.HasSuffix(h.s.doc.Path, ".bas") || h.s.doc != nil && strings.HasSuffix(h.s.doc.Path, ".asm")
	})
	h.waitLoaded()

	advanced := func(from int) bool { return r.Done() || r.Step != from }
	wait := func(what string, from int, d time.Duration) {
		t.Helper()
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			h.frame()
			if advanced(from) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("step %d (%s): %s: the goal was not met; status %q", from+1, r.T.Steps[from].Title, what, h.s.status)
	}
	stopSession := func() {
		h.s.runCommand(ide.CmdStop)
		h.waitFor("the session to end", func() bool { return !h.s.ctl.SessionRunning() && h.idle() })
	}

	for guard := 0; !r.Done() && guard < 80; guard++ {
		from, st := r.Step, r.Cur()
		switch st.Goal.Kind {
		case tutorial.GoalText:
			h.s.tutInsertSolution()
			wait("typing the solution", from, 10*time.Second)
		case tutorial.GoalBuild:
			h.s.runCommand(ide.CmdBuild)
			wait("build", from, 60*time.Second)
		case tutorial.GoalRun:
			h.s.runCommand(ide.CmdRun)
			wait("run", from, 90*time.Second)
		case tutorial.GoalMem:
			// The program runs from the step before; the check reads the
			// byte of the machine every 600 ms.
			if !h.s.ctl.SessionRunning() {
				t.Fatalf("step %d: no emulator is running for the memory check", from+1)
			}
			wait("memory value", from, 30*time.Second)
			// The program must keep running, not just have started: a
			// raster interrupt that fires once and never again would pass
			// the byte checks above. (The border and the vector cannot be
			// sampled: the monitor stops the machine at the same raster
			// line each time. The counter and the sprite position can.)
			sample := func(addr uint16, n int) int {
				seen := map[byte]bool{}
				for i := 0; i < n; i++ {
					v, err := h.s.ctl.ReadMemory(addr)
					if err != nil {
						t.Fatal(err)
					}
					seen[v] = true
					time.Sleep(50 * time.Millisecond)
				}
				return len(seen)
			}
			switch st.Title {
			case "Is the interrupt on?":
				if n := sample(0xC000, 40); n < 10 {
					t.Errorf("the raster interrupt does not keep firing: the frame counter took %d values", n)
				}
			case "Sprite on?":
				if n := sample(0xD000, 30); n < 10 {
					t.Errorf("the sprite does not move: %d positions", n)
				}
			}
		case tutorial.GoalDebug:
			if h.s.ctl.SessionRunning() {
				stopSession()
			}
			h.s.runCommand(ide.CmdDebug)
			wait("debug", from, 90*time.Second)
		case tutorial.GoalBreakpoint:
			wait("breakpoint hit", from, 60*time.Second)
		default: // read
			if strings.Contains(strings.ToLower(st.Title), "breakpoint") {
				text := string(h.s.doc.Buf.Bytes())
				i := strings.Index(strings.ToLower(text), "inx")
				if i < 0 {
					t.Fatalf("no INX line for the breakpoint:\n%s", text)
				}
				h.s.ed.SetCaret(i + 1)
				h.frame()
				h.s.runCommand(ide.CmdToggleBreakpoint)
				h.frame()
			}
			r.Next(h.s.tutFacts())
		}
		if r.Step == from && !r.Done() && st.Goal.Kind != tutorial.GoalRead {
			t.Fatalf("step %d did not move", from+1)
		}
	}
	if !r.Done() {
		t.Fatalf("the tutorial stopped at step %d", r.Step+1)
	}
	if h.s.ctl.SessionRunning() {
		stopSession()
	}
}
