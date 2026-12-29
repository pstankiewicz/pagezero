package ide

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// markerPRG is a BASIC program that pokes n into $C000 and ends.
func markerPRG(n int) []byte {
	b := []byte{0x01, 0x08, 0x0f, 0x08, 0x0a, 0x00, 0x97}
	b = append(b, fmt.Sprintf("49152,%d", n)...)
	return append(b, 0, 0, 0)
}

// TestRealDiskEntryAutostart starts the second and the third file of a disk
// image through the monitor, with a real x64sc, and sees which one ran:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealDiskEntry -v
//
// It pins down the file number VICE takes in the autostart message: 1 is the
// first file, so the n-th directory entry (counted from 0) is n+1.
func TestRealDiskEntryAutostart(t *testing.T) {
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
	im, err := disk.Create(disk.D64, disk.Options{Name: "entries", ID: "ab"})
	if err != nil {
		t.Fatal(err)
	}
	// A separator line first: VICE lists it like any entry.
	sepName, _ := disk.FileName("----")
	if _, err := im.AddSeparator(sepName); err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"one", "two", "three"} {
		name, _ := disk.FileName(n)
		if _, err := im.AddFile(name, disk.PRG, markerPRG(11*(i+1))); err != nil {
			t.Fatal(err)
		}
	}
	img := filepath.Join(t.TempDir(), "e.d64")
	if err := os.WriteFile(img, im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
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
		return vice.Launch(ctx, cfg, prog)
	}
	ctl := NewController(deps, nil)
	r.ctl = ctl
	defer ctl.Shutdown()

	for entry, want := range map[uint16]byte{0: 11, 2: 11, 3: 22, 4: 33} {
		if err := ctl.Start(Job{Project: r.proj, Target: "main", Program: img, ProgramEntry: entry}); err != nil {
			t.Fatal(err)
		}
		waitStatus(t, ctl, func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
		s := vice.Active()
		if s == nil {
			t.Fatal("no active session")
		}
		// A load from the emulated drive runs in real time, which a loaded
		// machine stretches several times over: give it room.
		deadline := time.Now().Add(120 * time.Second)
		var got byte
		var polls int
		var lastErr error
		for time.Now().Before(deadline) && got != want {
			time.Sleep(300 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			m, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Start: 0xC000, End: 0xC000})
			_ = s.Client().Resume(ctx)
			cancel()
			polls++
			lastErr = err
			if err == nil {
				got = m[0]
			}
		}
		if got != want {
			t.Fatalf("entry %d: $C000 = %d, want %d (%d polls, last error %v)", entry, got, want, polls, lastErr)
		}
		ctl.Stop()
		waitStatus(t, ctl, idle)
	}
}

func waitStatus(t *testing.T, ctl *Controller, cond func(Status) bool) {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond(ctl.Status()) {
			return
		}
	}
	t.Fatalf("timed out; status %+v", ctl.Status())
}
