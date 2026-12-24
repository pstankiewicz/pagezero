package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// fakeMenu records what the native menu code sends to the platform.
type fakeMenu struct {
	installs []fakeInstall
	updates  [][]byte
	replies  []bool
	quits    int // terminate calls
}

func (f *fakeMenu) replyTerminate(ok bool) { f.replies = append(f.replies, ok) }

func (f *fakeMenu) terminate() { f.quits++ }

type fakeInstall struct {
	gen   uint32
	rows  []nmRow
	state []byte
}

func (f *fakeMenu) install(gen uint32, rows []nmRow, state []byte) {
	f.installs = append(f.installs, fakeInstall{gen, slices.Clone(rows), slices.Clone(state)})
}

func (f *fakeMenu) update(gen uint32, state []byte) {
	f.updates = append(f.updates, slices.Clone(state))
}

// nativeHarness is a window whose menus go to a fake native bar. HOME is a
// temporary folder: the user's settings are not read.
func nativeHarness(t *testing.T) (*harness, *fakeMenu) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	h := newHarness(t, "", nil)
	f := &fakeMenu{}
	h.s.nm.be = f
	h.s.nm.q = newNMQueue()
	h.s.nm.q.setWake(func() {})
	h.frame()
	h.s.nativeMenuSync()
	if len(f.installs) != 1 {
		t.Fatalf("%d installs after the first frame, want 1", len(f.installs))
	}
	return h, f
}

// rowOf finds the row of a command in the IDE's menus or the application
// menu.
func rowOf(rows []nmRow, c ide.Command) int {
	for i, r := range rows {
		if r.kind == nmItem && r.item.cmd == c {
			return i
		}
	}
	return -1
}

// nsDecode turns a key equivalent back into a keymap key.
func nsDecode(equiv string, mask uint) (key.Name, key.Modifiers) {
	var mods key.Modifiers
	if mask&nsShift != 0 {
		mods |= key.ModShift
	}
	if mask&nsControl != 0 {
		mods |= key.ModCtrl
	}
	if mask&nsOption != 0 {
		mods |= key.ModAlt
	}
	if mask&nsCommand != 0 {
		mods |= key.ModCommand
	}
	for n, e := range nsKeyNames {
		if e == equiv {
			return n, mods
		}
	}
	r := []rune(equiv)
	switch {
	case len(r) == 1 && r[0] >= nsF1 && r[0] < nsF1+35:
		return key.Name("F" + strconv.Itoa(int(r[0]-nsF1)+1)), mods
	case len(r) == 1 && r[0] >= 'a' && r[0] <= 'z':
		return key.Name(strings.ToUpper(equiv)), mods
	}
	return key.Name(equiv), mods
}

func TestNSKeyEquivalent(t *testing.T) {
	for _, c := range []struct {
		name  key.Name
		mods  key.Modifiers
		equiv string
		mask  uint
		ok    bool
	}{
		{"R", key.ModCommand, "r", nsCommand, true},
		{"R", key.ModCommand | key.ModShift, "r", nsCommand | nsShift, true},
		{".", key.ModCommand | key.ModAlt, ".", nsCommand | nsOption, true},
		{"\\", key.ModCommand | key.ModShift, "\\", nsCommand | nsShift, true},
		// The bookmarks and Restart: the unshifted key with Shift in the
		// mask, the chord the window gets (Gio's shortcutkeys.go).
		{"]", key.ModCommand | key.ModAlt | key.ModShift, "]", nsCommand | nsOption | nsShift, true},
		{"[", key.ModCommand | key.ModAlt | key.ModShift, "[", nsCommand | nsOption | nsShift, true},
		{".", key.ModCommand | key.ModAlt | key.ModShift, ".", nsCommand | nsOption | nsShift, true},
		{"1", key.ModCommand, "1", nsCommand, true},
		{key.NameF5, 0, "", 0, true},
		{key.NameF10, key.ModCommand, "", nsCommand, true},
		{key.NameF12, key.ModShift, "", nsShift, true},
		{key.NameTab, key.ModCtrl, "\t", nsControl, true},
		{key.NameTab, key.ModCtrl | key.ModShift, "\t", nsControl | nsShift, true},
		{key.NameUpArrow, key.ModCommand | key.ModAlt, "", nsCommand | nsOption, true},
		{key.NameEscape, 0, "\x1b", 0, true},
		{key.NameReturn, key.ModCommand, "\r", nsCommand, true},
		{key.NameDeleteForward, 0, "", 0, true},
		{"R", key.ModSuper, "", 0, false},
		{"F0", 0, "", 0, false},
		{"Fx", 0, "", 0, false},
		{"Back", 0, "", 0, false},
		{"", 0, "", 0, false},
	} {
		equiv, mask, ok := nsKeyEquivalent(c.name, c.mods)
		if equiv != c.equiv || mask != c.mask || ok != c.ok {
			t.Errorf("%q %v: got %q %#x %v, want %q %#x %v", c.name, c.mods, equiv, mask, ok, c.equiv, c.mask, c.ok)
		}
	}
}

// TestNativeMenuKeysFollowTheKeymap checks, for both presets on macOS, that
// every IDE item shows the key the drawn menu shows (the command's first
// binding, which TestEveryMenuShortcutRunsItsCommand presses), that those
// keys are only shown (the window handles them), and that the standard
// items that act on their keys never take a key of the keymap.
func TestNativeMenuKeysFollowTheKeymap(t *testing.T) {
	for _, preset := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		t.Run(preset, func(t *testing.T) {
			h, _ := nativeHarness(t)
			km, _ := ide.PresetFor(preset, true)
			h.s.keymap = km
			rows := h.s.nativeMenuRows()
			shown := 0
			for _, r := range rows {
				if r.kind != nmItem {
					continue
				}
				if r.role == roleNone && !r.perform {
					var bs []ide.Binding
					if r.item.cmd != "" {
						bs = km.Keys(r.item.cmd)
					}
					want, wantMask := "", uint(0)
					if len(bs) > 0 {
						want, wantMask, _ = nsKeyEquivalent(bs[0].Name, bs[0].Modifiers)
					}
					if r.key != want || r.mods != wantMask {
						t.Errorf("%s: key %q %#x, want %q %#x", r.item.cmd, r.key, r.mods, want, wantMask)
					}
					if r.key != "" {
						shown++
						n, m := nsDecode(r.key, r.mods)
						if n != bs[0].Name || m != bs[0].Modifiers {
							t.Errorf("%s: %q %#x reads back as %v %v, want %v %v", r.item.cmd, r.key, r.mods, n, m, bs[0].Name, bs[0].Modifiers)
						}
					}
					continue
				}
				if !r.perform {
					t.Errorf("%q: a standard item that does not act on its key", r.title)
				}
				if r.key == "" || r.item.cmd != "" {
					continue
				}
				n, m := nsDecode(r.key, r.mods)
				if c, bound := km.Match(key.Event{Name: n, Modifiers: m, State: key.Press}); bound {
					t.Errorf("%q takes %v %v, which the keymap binds to %s", r.title, m, n, c)
				}
			}
			if shown < 30 {
				t.Errorf("only %d items show a key", shown)
			}
		})
	}
}

// TestNativeMenuStandardKeyYieldsToKeymap binds Cmd+M (Minimize) to a
// command: the Window menu then shows no key for Minimize, and the IDE item
// shows Cmd+M.
func TestNativeMenuStandardKeyYieldsToKeymap(t *testing.T) {
	h, _ := nativeHarness(t)
	km, _ := ide.PresetFor(ide.PresetVSCode, true)
	km.Set(ide.Binding{Command: ide.CmdBuild, Name: "M", Modifiers: key.ModCommand})
	h.s.keymap = km
	rows := h.s.nativeMenuRows()
	for _, r := range rows {
		if r.role == roleMinimize && r.key != "" {
			t.Errorf("Minimize keeps %q although the keymap binds Cmd+M", r.key)
		}
	}
	if i := rowOf(rows, ide.CmdBuild); i < 0 || rows[i].key != "b" {
		t.Errorf("Build row %d does not show its first key", i)
	}
}

func TestNativeMenuRows(t *testing.T) {
	h, f := nativeHarness(t)
	rows := f.installs[0].rows
	// Balanced submenus; no separator at the top or bottom of a menu or
	// next to another.
	depth := 0
	for i, r := range rows {
		switch r.kind {
		case nmSubmenu:
			depth++
		case nmEnd:
			depth--
			if depth < 0 {
				t.Fatalf("row %d: end without a submenu", i)
			}
			if rows[i-1].kind == nmSep {
				t.Errorf("row %d: separator at the bottom of a menu", i-1)
			}
		case nmSep:
			if p := rows[i-1].kind; p == nmSep || p == nmSubmenu {
				t.Errorf("row %d: separator after %v", i, p)
			}
		}
	}
	if depth != 0 {
		t.Fatalf("%d submenus not closed", depth)
	}
	// The bar: the application menu, the IDE's menus, Window, Help.
	var tops []string
	var roles []nmRole
	depth = 0
	for _, r := range rows {
		if r.kind == nmSubmenu && depth == 0 {
			tops = append(tops, r.title)
			roles = append(roles, r.role)
		}
		switch r.kind {
		case nmSubmenu:
			depth++
		case nmEnd:
			depth--
		}
	}
	want := []string{nmAppName}
	want = append(want, h.s.menu.titles[:len(h.s.menu.titles)-1]...)
	want = append(want, "Window", "Help")
	if !slices.Equal(tops, want) {
		t.Errorf("bar %q, want %q", tops, want)
	}
	if roles[0] != roleAppMenu || roles[len(roles)-2] != roleWindowMenu || roles[len(roles)-1] != roleHelpMenu {
		t.Errorf("roles %v", roles)
	}
	// Every command of the drawn menus is there once, except those the
	// application menu has instead (once, there) and the in-window bar's.
	count := map[ide.Command]int{}
	for _, r := range rows {
		if r.item.cmd != "" {
			count[r.item.cmd]++
		}
	}
	for _, c := range menuCommands(h.s) {
		switch c {
		case ide.CmdViewMenu:
			if count[c] != 0 {
				t.Errorf("%s is in the native bar", c)
			}
		default:
			if count[c] != 1 {
				t.Errorf("%s is %d times in the native bar", c, count[c])
			}
		}
	}
	quit := rows[rowOf(rows, ide.CmdFileExit)]
	if quit.title != "Quit PageZero" || quit.key != "q" || quit.mods != nsCommand || !quit.perform {
		t.Errorf("quit row %+v", quit)
	}
	// Settings shows its own binding (Cmd+, on a Mac, Ctrl+, elsewhere, where
	// the fake backend runs with the keymap of that system).
	wantMods := uint(nsCommand)
	if bs := h.s.keymap.Keys(ide.CmdSettingsOpen); len(bs) > 0 {
		_, wantMods, _ = nsKeyEquivalent(bs[0].Name, bs[0].Modifiers)
	}
	if s := rows[rowOf(rows, ide.CmdSettingsOpen)]; s.key != "," || s.mods != wantMods || !s.perform {
		t.Errorf("settings row %+v", s)
	}
	// The drawn bar is gone; the command that focuses it is off.
	if got := h.s.layoutMenuBar(h.gtxNow()); got != 0 {
		t.Errorf("menu bar height %d with the native bar", got)
	}
	if h.s.cmdEnabled(ide.CmdViewMenu) {
		t.Error("view.menu enabled with the native bar")
	}
}

func TestNativeMenuStateAndRebuild(t *testing.T) {
	h, f := nativeHarness(t)
	s := h.s
	rows := f.installs[0].rows
	mm := rowOf(rows, ide.CmdViewMinimap)
	if mm < 0 {
		t.Fatal("no minimap row")
	}
	was := f.installs[0].state[mm]&nmChecked != 0

	// Nothing changed: nothing is sent.
	h.frame()
	s.nativeMenuSync()
	if len(f.updates) != 0 || len(f.installs) != 1 {
		t.Fatalf("%d updates, %d installs without a change", len(f.updates), len(f.installs))
	}

	// A check mark changes: only the state goes.
	s.runCommand(ide.CmdViewMinimap)
	h.frame()
	s.nativeMenuSync()
	if len(f.updates) != 1 || len(f.installs) != 1 {
		t.Fatalf("%d updates, %d installs after a toggle", len(f.updates), len(f.installs))
	}
	if now := f.updates[0][mm]&nmChecked != 0; now == was {
		t.Errorf("minimap check %v after the toggle, was %v", now, was)
	}

	// Another language rebuilds the rows, with their titles.
	s.setUILanguage("pl", false)
	h.frame()
	s.nativeMenuSync()
	if len(f.installs) != 2 {
		t.Fatalf("%d installs after the language change", len(f.installs))
	}
	in := f.installs[1]
	if in.gen == f.installs[0].gen {
		t.Error("the generation did not change")
	}
	if r := in.rows[rowOf(in.rows, ide.CmdFileExit)]; r.title != "Zakończ PageZero" {
		t.Errorf("quit title %q in Polish", r.title)
	}

	// Another keymap rebuilds them too.
	km, _ := ide.PresetFor(ide.PresetJetBrains, true)
	s.keymap = km
	h.frame()
	s.nativeMenuSync()
	if len(f.installs) != 3 {
		t.Fatalf("%d installs after the keymap change", len(f.installs))
	}

	// And a new recent file.
	s.sess.RecentFiles = append(s.sess.RecentFiles, "/tmp/x.asm")
	h.frame()
	s.nativeMenuSync()
	if len(f.installs) != 4 {
		t.Fatalf("%d installs after a new recent file", len(f.installs))
	}
}

func TestNativeMenuActions(t *testing.T) {
	h, f := nativeHarness(t)
	s := h.s
	in := f.installs[0]
	mm := rowOf(in.rows, ide.CmdViewMinimap)
	was := s.minimap

	// A stale generation is ignored.
	s.nm.q.push(nmTag(in.gen+1, mm))
	h.frame()
	if s.minimap != was {
		t.Fatal("an item of old rows ran")
	}
	// An out of range row is ignored.
	s.nm.q.push(nmTag(in.gen, len(in.rows)+5))
	h.frame()

	// The item runs in the next frame.
	s.nm.q.push(nmTag(in.gen, mm))
	h.frame()
	if s.minimap == was {
		t.Fatal("the minimap item did not run")
	}

	// A greyed out item does not run (Stop with nothing running).
	stop := rowOf(in.rows, ide.CmdStop)
	if s.cmdEnabled(ide.CmdStop) {
		t.Skip("stop is enabled")
	}
	s.status = ""
	s.nm.q.push(nmTag(in.gen, stop))
	h.frame()
	if s.status != "" {
		t.Errorf("disabled stop ran: %q", s.status)
	}

	// The queue is bounded.
	for i := 0; i < 3*maxNMQueue; i++ {
		s.nm.q.push(nmTag(in.gen+7, 0))
	}
	if n := len(s.nm.q.take()); n != maxNMQueue {
		t.Errorf("queue kept %d, want %d", n, maxNMQueue)
	}
}

// TestNativeMenuOffByDefault: without a native window (tests, Windows,
// Linux) the bar is drawn and nothing is sent.
func TestNativeMenuOffByDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	h := newHarness(t, "", nil)
	if h.s.nm.on() {
		t.Fatal("native bar on without a window")
	}
	h.s.nativeMenuSync() // no backend: nothing to do, no panic
	if got := h.s.layoutMenuBar(h.gtxNow()); got == 0 {
		t.Error("no drawn menu bar")
	}
	if !h.s.cmdEnabled(ide.CmdViewMenu) {
		t.Error("view.menu disabled with the drawn bar")
	}
}

// gtxNow is a context for calling one layout function outside a frame.
func (h *harness) gtxNow() layout.Context {
	var ops op.Ops
	return layout.Context{Ops: &ops, Constraints: layout.Exact(h.size), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: h.router.Source()}
}

// TestNativeMenuBlockedByDialog: while a dialog of the window takes the
// input, the IDE's items are greyed out and a chosen one does not run, as
// the keys and the drawn bar are blocked then.
func TestNativeMenuBlockedByDialog(t *testing.T) {
	h, f := nativeHarness(t)
	s := h.s
	in := f.installs[0]
	mm := rowOf(in.rows, ide.CmdViewMinimap)
	quit := rowOf(in.rows, ide.CmdFileExit)
	s.showModal("title", "message", modalBtn{label: "OK"})
	h.frame()
	s.nativeMenuSync()
	if len(f.updates) != 1 {
		t.Fatalf("%d updates after a dialog opened", len(f.updates))
	}
	st := f.updates[0]
	if st[mm]&nmEnabled != 0 || st[quit]&nmEnabled != 0 {
		t.Error("IDE items enabled under a dialog")
	}
	for i, r := range in.rows {
		if r.role != roleNone && st[i]&nmEnabled == 0 {
			t.Errorf("%q greyed out under a dialog", r.title)
		}
	}
	was := s.minimap
	s.nm.q.push(nmTag(in.gen, mm))
	h.frame()
	if s.minimap != was {
		t.Error("an item ran under a dialog")
	}
	s.cancelModal()
	h.frame()
	s.nativeMenuSync()
	if last := f.updates[len(f.updates)-1]; last[mm]&nmEnabled == 0 {
		t.Error("minimap item still grey after the dialog closed")
	}
}

// BenchmarkNativeMenuState is the cost the native bar adds to a frame: the
// state of every row.
func BenchmarkNativeMenuState(b *testing.B) {
	home := b.TempDir()
	b.Setenv("HOME", home)
	b.Setenv("USERPROFILE", home)
	tr, err := i18n.New("en")
	if err != nil {
		b.Fatal(err)
	}
	s := newState(Options{Tr: tr}, func() {})
	rows := s.nativeMenuRows()
	var st []byte
	b.ReportAllocs()
	for b.Loop() {
		st = s.nativeMenuState(rows, st[:0])
	}
	b.ReportMetric(float64(len(rows)), "rows")
}

// TestNMQueueNeverBlocks: AppKit's main thread pushes and pokes the queue.
// It must not wait for the window's wakeup: on the main thread Gio's
// Invalidate takes the window's lock twice and deadlocks (the hang of the
// first prototype). Here the wakeup blocks until released; push and poke
// must still return at once, and the wakeup must still happen.
func TestNMQueueNeverBlocks(t *testing.T) {
	q := newNMQueue()
	release := make(chan struct{})
	woke := make(chan struct{}, 4*maxNMQueue)
	q.setWake(func() { <-release; woke <- struct{}{} })
	done := make(chan struct{})
	go func() {
		for i := 0; i < 2*maxNMQueue; i++ {
			q.push(nmTag(1, i))
		}
		q.poke()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("push or poke waited for the wakeup")
	}
	if n := len(q.take()); n != maxNMQueue {
		t.Errorf("queue kept %d, want %d", n, maxNMQueue)
	}
	close(release)
	select {
	case <-woke:
	case <-time.After(20 * time.Second):
		t.Fatal("no wakeup")
	}
}

// TestNativeTerminate: macOS asks to quit (Dock, logout, Cmd+Q). Every
// request ends with exactly one answer: "yes" after the session is saved
// and VICE stopped (nmBeforeQuit), or "no". The window is never closed on
// the way: during macOS's wait it would not be freed, and the process would
// stay without a window.
func TestNativeTerminate(t *testing.T) {
	h, f := nativeHarness(t)
	s := h.s
	closed, before := 0, 0
	s.closeWindow = func() { closed++ }
	old := nmBeforeQuit
	nmBeforeQuit = func(*state) { before++ }
	defer func() { nmBeforeQuit = old }()
	reset := func() { s.nm.quitAsked, s.nm.quitting = false, false; f.replies = nil; before = 0 }
	answer := func(want bool) {
		t.Helper()
		if len(f.replies) != 1 || f.replies[0] != want {
			t.Fatalf("replies %v, want [%v]", f.replies, want)
		}
		if b := before > 0; b != want || before > 1 {
			t.Fatalf("before-quit ran %d times, answer %v", before, want)
		}
		if closed != 0 {
			t.Fatalf("the window was closed %d times", closed)
		}
	}

	// Nothing unsaved: yes at once; a second request while quitting: nothing.
	s.nm.q.push(nmTerminateTag)
	h.frame()
	answer(true)
	s.nm.q.push(nmTerminateTag)
	h.frame()
	answer(true)

	// File > Exit (and Quit PageZero, Cmd+Q) goes through macOS.
	reset()
	s.runCommand(ide.CmdFileExit)
	if f.quits != 1 || s.modal != nil || len(f.replies) != 0 {
		t.Fatalf("file.exit: %d terminate calls, modal %v, replies %v", f.quits, s.modal != nil, f.replies)
	}

	// An unsaved file, then Cancel: no.
	s.ed.InsertText("x") // typing on the start screen does nothing
	if len(s.unsavedNames()) == 0 {
		t.Fatal("nothing unsaved after typing")
	}
	s.nm.q.push(nmTerminateTag)
	h.frame()
	if s.modal == nil || len(f.replies) != 0 {
		t.Fatalf("no question about unsaved files (replies %v)", f.replies)
	}
	s.cancelModal()
	h.frame()
	answer(false)
	if s.nm.quitAsked {
		t.Fatal("still asking after Cancel")
	}

	// Again, Don't Save: yes.
	reset()
	s.nm.q.push(nmTerminateTag)
	h.frame()
	if s.modal == nil {
		t.Fatal("no question the second time")
	}
	for i, b := range s.modal.btns {
		if !b.def && !b.cancel {
			s.answerModal(i)
			break
		}
	}
	h.frame()
	answer(true)

	// Under another dialog: no.
	reset()
	s.showModal("title", "message", modalBtn{label: "OK"})
	s.nm.q.push(nmTerminateTag)
	h.frame()
	answer(false)
	s.cancelModal()
}

// TestNativeTerminateSave: quitting with an unsaved file and Save All saves
// it and answers yes.
func TestNativeTerminateSave(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	p := filepath.Join(t.TempDir(), "a.asm")
	if err := os.WriteFile(p, []byte("\trts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, p, nil)
	f := &fakeMenu{}
	h.s.nm.be = f
	h.s.nm.q = newNMQueue()
	h.s.nm.q.setWake(func() {})
	s := h.s
	before := 0
	old := nmBeforeQuit
	nmBeforeQuit = func(*state) { before++ }
	defer func() { nmBeforeQuit = old }()
	h.typeText("x")
	if len(s.unsavedNames()) != 1 {
		t.Fatalf("unsaved %v", s.unsavedNames())
	}
	s.nm.q.push(nmTerminateTag)
	h.frame()
	if s.modal == nil {
		t.Fatal("no question about the unsaved file")
	}
	for i, b := range s.modal.btns {
		if b.def {
			s.answerModal(i)
			break
		}
	}
	h.frame()
	if len(f.replies) != 1 || !f.replies[0] || before != 1 {
		t.Fatalf("replies %v, before-quit %d", f.replies, before)
	}
	if data, _ := os.ReadFile(p); !strings.Contains(string(data), "x") {
		t.Errorf("not saved: %q", data)
	}
}

// R67A-P2: the macOS quit reads the window position and runs the exit
// cleanup once, as the close of the window does.
func TestNativeQuitRunsExitCleanup(t *testing.T) {
	h, _ := nativeHarness(t)
	s := h.s
	read := 0
	s.readPlacement = func() { read++ }
	s.disk.runDir = filepath.Join(t.TempDir(), "run")
	if err := os.MkdirAll(s.disk.runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dir := s.disk.runDir
	nmBeforeQuit(s)
	nmBeforeQuit(s) // the DestroyEvent path calls it again
	if read != 1 {
		t.Errorf("the window position was read %d times, want 1", read)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("the run folder is still there after the quit")
	}
	if !s.exitDone {
		t.Error("exitCleanup did not run")
	}
}
