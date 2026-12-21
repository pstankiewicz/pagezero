package ui

import (
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// settleStartup runs frames until the background workers (assembly, git,
// snippets, project scan) are done and the frame that took their results in
// asked for nothing more. It waits on the workers' own state, not on a clock.
func (h *harness) settleStartup() {
	h.t.Helper()
	h.waitFor("the start-up workers", func() bool {
		if h.s.gut.Busy() || h.s.git.Busy() || h.s.snip.ch != nil || h.s.wsCh != nil {
			return false
		}
		_, due := h.router.WakeupTime()
		return !due
	})
}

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
	h.settleStartup()
	h.frame()
	h.router.WakeupTime() // the router keeps a request until it is taken
	wakes.Store(0)
	// Safe on a slow machine: this only looks for wake-ups that nothing
	// should cause; waiting longer lets a stray timer show, never hides it.
	time.Sleep(700 * time.Millisecond)
	h.frame()
	if n := wakes.Load(); n != 0 {
		t.Fatalf("%d wake-ups in an idle window", n)
	}
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a frame is due in an idle window")
	}
}

// Start-up work that ends late (a slow or loaded machine) must not ask for a
// frame when its result changes nothing on screen: the bench's idle window,
// and a user's idle window, would pay a whole frame for it.
func TestLateStartupWorkAsksForNoFrame(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "start:\n  \n",
	})
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	var wakes atomic.Int64
	h := &harness{t: t, size: image.Pt(1000, 700)}
	h.s = newState(Options{Tr: tr, Path: root, Config: cfg}, func() { wakes.Add(1) })
	t.Cleanup(h.s.scriptsShutdown)
	// The theme is applied before the first frame, which draws it anyway.
	if n := wakes.Load(); n != 0 {
		t.Fatalf("%d wake-ups before the first frame", n)
	}
	h.frame()
	h.waitLoaded()
	// the load ends on its own goroutine, without a frame to take it in
	loaded := func(what string) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for len(h.s.snip.ch) != 1 {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
			time.Sleep(2 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
	}
	h.waitFor("the first load to start", func() bool { return h.s.snip.started })
	h.settleStartup()
	h.s.snippetsReload()
	loaded("the snippet load")
	h.router.WakeupTime()
	wakes.Store(0)

	// A theme that is already in use asks for nothing.
	h.s.applyTheme(h.s.themeCommitted.ID, false)
	// A reload that finds no snippet files, where none were known, asks for
	// nothing either; the next frame takes the result in.
	h.s.snippetsReload()
	loaded("the second snippet load")
	if n := wakes.Load(); n != 0 {
		t.Fatalf("%d wake-ups for results that change nothing", n)
	}
	h.frame()
	if h.s.snip.ch != nil {
		t.Fatal("the next frame did not take the snippet load in")
	}

	// A load that finds a snippet does ask for a frame.
	p := filepath.Join(h.s.userSnippetDir(), "asm.toml")
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, []byte(snipUserAsm), 0o644))
	h.s.snippetsReload()
	h.waitFor("a wake-up for the snippets", func() bool { return wakes.Load() > 0 })
}

// Flow, X-ray and the Variables Map, visible and unchanged, ask for no frame
// (A13-S6, ux-principles 7.2).
func TestNoWakeWhileIdleNewViews(t *testing.T) {
	cases := []struct {
		name string
		open func() *harness
	}{
		{"flow", func() *harness { h := flowHarness(t, "en"); flowOpen(t, h); return h }},
		{"xray", func() *harness { h := xrayHarness(t, "en"); xrayOpen(t, h); return h }},
		{"vars", func() *harness {
			h := varsHarness(t, "en", uiVars)
			h.s.runCommand(ide.CmdViewVarsMap)
			h.frame()
			return h
		}},
	}
	for _, c := range cases {
		h := c.open()
		for i := 0; i < 3; i++ {
			h.frame()
		}
		h.settleStartup()
		h.frame()
		var wakes atomic.Int64
		h.s.wake = func() { wakes.Add(1) }
		h.router.WakeupTime()
		// A "nothing happens" window: a longer wait can only show more wakes.
		time.Sleep(700 * time.Millisecond)
		h.frame()
		if n := wakes.Load(); n != 0 {
			t.Errorf("%s: %d wake-ups while idle", c.name, n)
		}
		if _, ok := h.router.WakeupTime(); ok {
			t.Errorf("%s: a frame is due while idle", c.name)
		}
	}
}

// A window with a settings file asks for no frame while idle, past the
// refresh interval of the settings cache, and when the window loses and gets
// the focus with the file unchanged: the reload finds what is shown already.
func TestNoWakeWhileIdleWithSettingsFile(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "start:\n  \n",
	})
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	if err := settings.SetEmulatorVideo(cfg.SettingsPath(), "ntsc"); err != nil {
		t.Fatal(err)
	}
	var wakes atomic.Int64
	h := &harness{t: t, size: image.Pt(1000, 700)}
	h.s = newState(Options{Tr: tr, Path: root, Config: cfg}, func() { wakes.Add(1) })
	t.Cleanup(h.s.scriptsShutdown)
	h.frame()
	h.waitLoaded()
	h.settleStartup()
	// Take in the first settings load and the work a focus starts.
	h.waitFor("the settings load", func() bool { n, _ := h.s.uiFlags(); return n })
	h.s.onFocus()
	// Take in every start-up and focus result: frames until half a second
	// passes without a wake-up.
	for quiet, n := 0, 0; quiet < 2; n++ {
		if n > 100 {
			t.Fatal("the window never went quiet")
		}
		wakes.Store(0)
		// The loop counts quiet windows and has a 100-window cap, so a slow
		// machine only takes more windows.
		time.Sleep(500 * time.Millisecond)
		h.frame()
		if wakes.Load() == 0 {
			quiet++
		} else {
			quiet = 0
		}
	}
	h.router.WakeupTime()
	wakes.Store(0)
	// Past the cache's refresh interval, with frames drawn only when asked for.
	end := time.Now().Add(hwToolsTTL + 1500*time.Millisecond)
	for time.Now().Before(end) {
		time.Sleep(100 * time.Millisecond)
		if wakes.Load() > 0 {
			break
		}
		h.frame() // the shell calls the cache on every frame
	}
	h.s.hwRefresh()
	// "Nothing happens": the refresh is synchronous, the sleep only gives a
	// stray wake-up time to show; a slow machine cannot make it pass wrongly.
	time.Sleep(300 * time.Millisecond)
	if n := wakes.Load(); n != 0 {
		t.Fatalf("%d wake-ups from the settings cache with an unchanged file", n)
	}
	// Focus out and in with the file unchanged: the recheck reads nothing new.
	h.s.hwInvalidate()
	h.frame()
	// "Nothing happens" window, as above.
	time.Sleep(300 * time.Millisecond)
	if n := wakes.Load(); n != 0 {
		t.Fatalf("%d wake-ups for a reload that found nothing new", n)
	}
}
