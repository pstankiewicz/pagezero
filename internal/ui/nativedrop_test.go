package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCleanDropPaths(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "a.sid")
	var many []string
	for range maxDropFiles + 10 {
		many = append(many, abs)
	}
	long := filepath.Join(filepath.Dir(abs), strings.Repeat("x", maxDropPath))
	got := cleanDropPaths(append([]string{"", "rel/a.sid", abs + "\x00", long, abs}, many...))
	if len(got) != maxDropFiles || got[0] != abs {
		t.Fatalf("kept %d, first %q", len(got), got[0])
	}
	if runtime.GOOS != "windows" {
		if g := cleanDropPaths([]string{"/a/../b/c.sid"}); len(g) != 1 || g[0] != "/b/c.sid" {
			t.Errorf("not cleaned: %q", g)
		}
	}
}

func TestDropQueueWakesAndBounds(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "a.sid")
	var q dropQueue
	var mu sync.Mutex
	woke := 0
	q.setWake(func() { mu.Lock(); woke++; mu.Unlock() })
	q.push([]string{"nothing/absolute"}) // dropped: no wake
	if len(q.take()) != 0 || woke != 0 {
		t.Fatal("a bad drop was queued")
	}
	var wg sync.WaitGroup
	for range 3 * maxDropBatches {
		wg.Add(1)
		go func() { defer wg.Done(); q.push([]string{abs}) }()
	}
	wg.Wait()
	if n := len(q.take()); n != maxDropBatches {
		t.Errorf("queued %d batches, want %d", n, maxDropBatches)
	}
	if len(q.take()) != 0 {
		t.Error("take did not empty the queue")
	}
}

// TestDropQueueNeverWaitsForTheWakeup: the platform pushes on its own thread
// (AppKit's main thread on macOS), where waiting for the window's wakeup
// deadlocks (Gio's Invalidate on the main thread takes its lock twice). The
// wakeup here blocks until released; push must return at once and the
// wakeup must still happen.
func TestDropQueueNeverWaitsForTheWakeup(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "a.sid")
	var q dropQueue
	release := make(chan struct{})
	woke := make(chan struct{}, 1)
	q.setWake(func() {
		<-release
		select {
		case woke <- struct{}{}:
		default:
		}
	})
	done := make(chan struct{})
	go func() { q.push([]string{abs}); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("push waited for the wakeup")
	}
	if n := len(q.take()); n != 1 {
		t.Errorf("queued %d batches, want 1", n)
	}
	close(release)
	select {
	case <-woke:
	case <-time.After(20 * time.Second):
		t.Fatal("no wakeup")
	}
}

// A drop that the platform code pushes from its own thread reaches dropPaths
// in the next frame, like a drop delivered by Gio.
func TestNativeDropReachesTheProject(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	ext := filepath.Join(t.TempDir(), "Tune.sid")
	if err := os.WriteFile(ext, tunePSID(0x2000, 0x100), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { s.dropq.push([]string{ext, "relative.sid"}); close(done) }()
	<-done
	h.frame()
	if len(s.ws.Project.Music) != 1 {
		t.Fatalf("music %+v status %q", s.ws.Project.Music, s.status)
	}
	if len(s.dropq.take()) != 0 {
		t.Error("the queue was not drained by the frame")
	}
}
