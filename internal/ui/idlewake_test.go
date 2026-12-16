package ui

import (
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/i18n"
)

// Once started and drawn, a window with a project open owes nobody a frame:
// no timer, ticker, poll or watcher asks for one while nothing happens.
// (ux-principles section 7: nothing runs while idle.)
func TestNoWakeWhileIdle(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"main.asm", "a.asm", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("lda #1\nrts\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	var wakes atomic.Int64
	h := &harness{t: t, size: image.Pt(1000, 700)}
	h.s = newState(Options{Tr: tr, Path: filepath.Join(dir, "main.asm")}, func() { wakes.Add(1) })
	h.frame()
	h.frame()
	h.waitLoaded()
	h.frame()
	// Let the start-up goroutines (snippets, git, scans) finish, then count.
	time.Sleep(300 * time.Millisecond)
	h.frame()
	h.frame()
	h.router.WakeupTime() // the router keeps a request until it is taken
	wakes.Store(0)
	time.Sleep(700 * time.Millisecond)
	h.frame()
	if n := wakes.Load(); n != 0 {
		t.Fatalf("%d wake-ups in an idle window", n)
	}
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a frame is due in an idle window")
	}
}
