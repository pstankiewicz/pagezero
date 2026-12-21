//go:build darwin && !ios

package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"pagezero/internal/ide"
)

// TestNativeMenuCallbacksNeverBlock calls what AppKit calls when a menu
// opens, while the window's wakeup cannot finish: it must return. (Calling
// the wakeup on the main thread deadlocked the first prototype.)
func TestNativeMenuCallbacksNeverBlock(t *testing.T) {
	q := newNMQueue()
	release := make(chan struct{})
	defer close(release)
	q.setWake(func() { <-release })
	nmSink.Store(q)
	defer nmSink.Store(nil)
	done := make(chan struct{})
	go func() { pzNativeMenuOpened(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("menuWillOpen waited for the wakeup")
	}
}

// TestNativeMenuAppKit builds the real NSMenu bar from the rows (without
// installing it) and checks the items AppKit sees, and which keys the bar
// acts on: only the standard items' keys; the IDE's keys go to the window.
func TestNativeMenuAppKit(t *testing.T) {
	h, f := nativeHarness(t)
	nmSink.Store(h.s.nm.q)
	defer nmSink.Store(nil)
	in := f.installs[0]
	dump, _ := nmProbe(in.rows, in.state, "", 0)
	lines := strings.Split(strings.TrimSpace(dump), "\n")
	var tops []string
	for _, l := range lines {
		if strings.HasPrefix(l, "0\t") {
			tops = append(tops, strings.Split(l, "\t")[1])
		}
	}
	if len(tops) != len(h.s.menu.tops)+2 || tops[0] != nmAppName || tops[len(tops)-2] != "Window" || tops[len(tops)-1] != "Help" {
		t.Errorf("bar %q", tops)
	}
	want := []string{
		fmt.Sprintf("1\tQuit PageZero\t0071\t%d\t1\t0", nsCommand),
		fmt.Sprintf("1\tBuild\t0062\t%d\t", nsCommand|nsShift),
		fmt.Sprintf("1\tMinimize\t006D\t%d\t", nsCommand),
		fmt.Sprintf("1\tApply Changes to Running Program\t0061\t%d\t", nsCommand|nsOption|nsShift),
		fmt.Sprintf("1\tPause\t0070\t%d\t", nsCommand|nsOption|nsShift),
	}
	for _, w := range want {
		if !strings.Contains(dump, "\n"+w) {
			t.Errorf("no item %q in\n%s", w, dump)
		}
	}

	for _, c := range []struct {
		chars string
		mods  uint
		acts  int
		cmd   ide.Command
	}{
		{"r", nsCommand, 0, ""},             // Run: the window's key
		{"c", nsCommand, 0, ""},             // Copy: the focused editor's
		{"b", nsCommand | nsShift, 0, ""},   // Build
		{"", 0, 0, ""},                     // F5
		{"x", nsCommand | nsControl, 0, ""}, // nothing
		{"q", nsCommand, 1, ide.CmdFileExit},
		{",", nsCommand, 1, ide.CmdSettingsOpen},
	} {
		h.s.nm.q.take()
		_, got := nmProbe(in.rows, in.state, c.chars, c.mods)
		if got != c.acts {
			t.Errorf("%q %#x: bar acts %d, want %d", c.chars, c.mods, got, c.acts)
		}
		tags := h.s.nm.q.take()
		if c.cmd == "" {
			if len(tags) != 0 {
				t.Errorf("%q %#x queued %v", c.chars, c.mods, tags)
			}
			continue
		}
		if len(tags) != 1 {
			t.Errorf("%q %#x queued %v, want one item", c.chars, c.mods, tags)
			continue
		}
		if _, i := nmUntag(tags[0]); in.rows[i].item.cmd != c.cmd {
			t.Errorf("%q %#x queued row %d (%s), want %s", c.chars, c.mods, i, in.rows[i].item.cmd, c.cmd)
		}
	}
}
