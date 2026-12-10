package ide

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/encyclopedia"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// TestRealEncyclopediaDriveDebug debugs the drive code of the encyclopedia's
// fast loader (entry fast-loader, step 02) as a user would after Open step
// as project: the step's disk target is debugged with a breakpoint on the
// drive's read routine and one at the C64's finish, with a real x64sc and
// true drive emulation:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealEncyclopediaDriveDebug -v
func TestRealEncyclopediaDriveDebug(t *testing.T) {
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
	e := encyclopedia.Load().Get("fast-loader")
	if e == nil {
		t.Fatal("no entry fast-loader")
	}
	root := filepath.Join(t.TempDir(), "step")
	if err := e.Extract("02", root); err != nil {
		t.Fatal(err)
	}
	prj, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	lineOf := func(file, prefix string) int {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, prefix) {
				return i + 1
			}
		}
		t.Fatalf("%s: no line %q", file, prefix)
		return 0
	}
	readLine := lineOf("src/drive.asm", "read ")
	finishLine := lineOf("src/main.asm", "finish ")

	deps := DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) {
		s := settings.Default()
		s.Vice["c64"] = exe
		return s, nil
	}
	deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (Session, error) {
		cfg.SoundDevice = "dummy"
		cfg.StartTimeout = 60 * time.Second
		cfg.StopTimeout = 10 * time.Second
		cfg.ExtraArgs = append(cfg.ExtraArgs, "-drive8truedrive", "-drive8type", "1541")
		return vice.Launch(ctx, cfg, prog)
	}
	ctl := NewController(deps, nil)
	t.Cleanup(ctl.Shutdown)
	r := &realDebug{t: t, ctl: ctl, prj: prj}

	ctl.Breakpoints.SetProject(prj)
	if !ctl.ToggleBreakpoint("src/drive.asm", readLine) || !ctl.ToggleBreakpoint("src/main.asm", finishLine) {
		t.Fatal("breakpoints not set")
	}
	if bp, _ := ctl.Breakpoints.Get("src/drive.asm", readLine); bp.Unit != 8 {
		t.Fatalf("the drive line's breakpoint is for unit %d", bp.Unit)
	}
	if err := ctl.Start(Job{Project: prj, Target: prj.Targets[0].Name, Debug: true}); err != nil {
		t.Fatal(err)
	}

	// 1. The drive stops on the first line of read: it is about to read the
	// directory (track 18 in A).
	st := r.waitStop("the drive breakpoint", 0)
	s := st.Debug.Stop
	if !s.HasDrive || s.File != "src/drive.asm" || s.Line != readLine || s.Drive.A != 18 {
		t.Fatalf("drive stop %+v", s)
	}

	// 2. Off with the breakpoint: the load runs to the C64's finish, without
	// an error.
	if ctl.ToggleBreakpoint("src/drive.asm", readLine) {
		t.Fatal("breakpoint not removed")
	}
	gen := st.Debug.Gen
	ctl.Debug().Continue()
	st = r.waitStop("the C64 side", gen)
	r.wantStop("finish", st, "src/main.asm", finishLine, debugger.ReasonBreakpoint)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	snap := ctl.Debug().Fetch(ctx, Request{Want: WantMemory, MemAddr: 0xfd, MemLen: 1})
	if len(snap.Mem.Data) != 1 || snap.Mem.Data[0] != 0 {
		t.Fatalf("load error % x errs %v", snap.Mem.Data, snap.Errs)
	}
}
