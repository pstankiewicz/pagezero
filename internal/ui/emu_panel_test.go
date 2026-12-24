package ui

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/c64emu"
	"pagezero/internal/disk"
	"pagezero/internal/emu"
	"pagezero/internal/ide"
	"pagezero/internal/vicerom"
)

func TestEmuNothingExistsUntilUsed(t *testing.T) {
	h := newHarness(t, "", nil)
	h.frame()
	u := &h.s.emu
	if u.visible || u.sess != nil || u.ready != nil || u.starting || u.img != nil {
		t.Fatal("emulator state at startup is not empty")
	}
	for _, c := range []ide.Command{ide.CmdEmuPause, ide.CmdEmuReset, ide.CmdEmuWarp} {
		if on, _ := h.s.cmdState(c); on {
			t.Errorf("%s is on without a machine", c)
		}
		if h.s.specificReason(c) != h.s.tr.T("why_emu_not_started") {
			t.Errorf("%s: reason %q", c, h.s.specificReason(c))
		}
	}
	if on, _ := h.s.cmdState(ide.CmdEmuToggle); !on {
		t.Error("the panel cannot be opened")
	}
}

func TestEmuStartErrorTexts(t *testing.T) {
	h := newHarness(t, "", nil)
	for _, lang := range []string{"en", "pl"} {
		h.s.setUILanguage(lang, false)
		none := h.s.emuStartErrText(&emu.ROMError{Problem: emu.ROMsNoSource, Err: vicerom.ErrNotFound})
		if !strings.Contains(none, "VICE") || strings.Contains(none, "kernal_rom") {
			t.Errorf("%s: %q", lang, none)
		}
		bad := h.s.emuStartErrText(&emu.ROMError{Problem: emu.ROMsBadFile, Path: filepath.Join("C:", "roms", "k.bin"), Detail: "the image must be 8192 bytes", Size: 8192, Err: vicerom.ErrNotFound})
		if !strings.Contains(bad, "k.bin") || !strings.Contains(bad, "8192") {
			t.Errorf("%s: %q", lang, bad)
		}
	}
}

func TestEmuKeyMapping(t *testing.T) {
	h := newHarness(t, "", nil)
	u := &h.s.emu
	press := func(n key.Name) bool { return h.s.emuKey(key.Event{Name: n, State: key.Press}) }
	release := func(n key.Name) bool { return h.s.emuKey(key.Event{Name: n, State: key.Release}) }
	if !press("A") || u.count[1][2] != 1 {
		t.Fatal("A is not row 1, column 2")
	}
	press("A") // a repeat
	if u.count[1][2] != 1 {
		t.Fatal("a repeated press counted twice")
	}
	// Left is SHIFT with CRSR right; Shift held as well keeps SHIFT down.
	press(key.NameShift)
	press(key.NameLeftArrow)
	if u.count[1][7] != 2 || u.count[0][2] != 1 {
		t.Fatalf("shift %d, crsr %d", u.count[1][7], u.count[0][2])
	}
	release(key.NameLeftArrow)
	if u.count[1][7] != 1 || u.count[0][2] != 0 {
		t.Fatal("Left released SHIFT held by Shift")
	}
	release(key.NameShift)
	release("A")
	if u.count != [8][8]int8{} {
		t.Fatalf("keys left down: %v", u.count)
	}
	for _, n := range []key.Name{key.NameEscape, key.NameTab, emuCommodore, key.NameReturn, key.NameDeleteBackward, key.NameF8, "1", "-", "=", key.NameHome} {
		if _, ok := emuKeyMap[n]; !ok {
			t.Errorf("%q is not mapped", n)
		}
	}
	// The joystick takes the cursor keys and Space.
	h.s.emuJoyCycle()
	if u.joyPort != 2 || !press(key.NameUpArrow) || !press(key.NameSpace) || u.joy != 0x11 || u.count != [8][8]int8{} {
		t.Fatalf("joystick: port %d bits %02x", u.joyPort, u.joy)
	}
	h.s.emuReleaseAll()
	if u.joy != 0 {
		t.Fatal("joystick not released")
	}
	// The IDE keeps Cmd on a Mac (Ctrl is C= there) and Ctrl on Windows and
	// Linux (Alt is C= there): no filter takes those.
	banned := key.ModCommand | key.ModSuper // Cmd (and Super) everywhere
	if runtime.GOOS != "darwin" {
		banned |= key.ModCtrl // Alt is C= there and stays allowed
	}
	for _, f := range h.s.emuFilters() {
		if kf, ok := f.(key.Filter); ok && kf.Optional&banned != 0 {
			t.Fatalf("filter %+v takes a key the IDE keeps (%v)", kf, banned)
		}
	}
}

func TestEmuScaleIsIntegerWhenItFits(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want float32
	}{{384, 272, 1}, {800, 600, 2}, {1200, 600, 2}, {1200, 900, 3}, {192, 272, 0.5}, {0, 10, 0}} {
		if got := emuScale(c.w, c.h); got != c.want {
			t.Errorf("%dx%d: %v, want %v", c.w, c.h, got, c.want)
		}
	}
}

// TestEmuPanelRunsWithVICEROMs opens the panel with the ROMs of the local
// VICE (skipped without one), types on the C64 through the focused screen
// and checks that hiding the panel pauses the machine and the exit ends it.
func TestEmuPanelRunsWithVICEROMs(t *testing.T) {
	if _, err := exec.LookPath("x64sc"); err != nil {
		t.Skip("no VICE (x64sc) on the PATH")
	}
	h := newHarness(t, "", nil)
	h.frame()
	h.s.runCommand(ide.CmdEmuToggle)
	u := &h.s.emu
	deadline := time.Now().Add(20 * time.Second)
	for u.sess == nil || u.sess.Frames() < 160 {
		if time.Now().After(deadline) {
			t.Fatalf("no machine (note %q)", u.note)
		}
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	t.Cleanup(h.s.emuShutdown)
	if !u.pane.hasFocus {
		t.Fatal("the screen has no keyboard after the command")
	}
	if u.seq == 0 || u.img == nil {
		t.Fatal("no frame drawn")
	}
	// Type A and RETURN: BASIC answers ?SYNTAX ERROR.
	for _, n := range []key.Name{"A", key.NameReturn} {
		h.router.Queue(key.Event{Name: n, State: key.Press})
		h.frame()
		time.Sleep(60 * time.Millisecond)
		h.router.Queue(key.Event{Name: n, State: key.Release})
		h.frame()
		time.Sleep(60 * time.Millisecond)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		ok := false
		// The screen RAM has "?SYNTAX" somewhere.
		done := make(chan bool, 1)
		u.sess.Do(func(m *c64emu.Machine) {
			for i := 0x0400; i < 0x07E8-7; i++ {
				if m.PeekRAM(uint16(i)) == 0x3F && m.PeekRAM(uint16(i+1)) == 19 && m.PeekRAM(uint16(i+2)) == 25 {
					done <- true
					return
				}
			}
			done <- false
		})
		select {
		case ok = <-done:
		case <-time.After(time.Second):
		}
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no ?SYNTAX ERROR after typing A and RETURN")
		}
		h.frame()
		time.Sleep(20 * time.Millisecond)
	}
	h.s.runCommand(ide.CmdEmuToggle)
	h.frame()
	if !u.sess.Paused() || u.visible {
		t.Fatal("hiding the panel did not pause the machine")
	}
	h.s.emuShutdown()
	if u.sess != nil {
		t.Fatal("the session survived the exit")
	}
}

// TestEmuStartProgram is the end of the built-in run target: a built PRG is
// autostarted with its folder as drive 8; a cartridge is refused with a
// message.
func TestEmuStartProgram(t *testing.T) {
	h := newHarness(t, "", nil)
	h.frame()
	dir := t.TempDir()
	crt := filepath.Join(dir, "game.crt")
	h.s.emuStartProgram(crt)
	if h.s.emu.sess != nil || h.s.emu.starting || !strings.Contains(h.s.status, "game.crt") {
		t.Fatalf("a cartridge started the machine: %q", h.s.status)
	}
	if _, err := exec.LookPath("x64sc"); err != nil {
		t.Skip("no VICE (x64sc) on the PATH")
	}
	// LDA #$2A, STA $0400, JMP * at $C000.
	prg := filepath.Join(dir, "main.prg")
	if err := os.WriteFile(prg, []byte{0x00, 0xC0, 0xA9, 0x2A, 0x8D, 0x00, 0x04, 0x4C, 0x05, 0xC0}, 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.emuStartProgram(prg)
	t.Cleanup(h.s.emuShutdown)
	u := &h.s.emu
	deadline := time.Now().Add(20 * time.Second)
	for {
		h.frame()
		if u.sess != nil {
			got := make(chan uint16, 1)
			u.sess.Do(func(m *c64emu.Machine) { got <- m.Registers().PC })
			if pc := <-got; pc == 0xC005 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the program did not start (note %q, status %q)", u.note, h.s.status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !u.visible || !strings.Contains(h.s.status, "main.prg") {
		t.Fatalf("panel %v, status %q", u.visible, h.s.status)
	}
}

// A built disk image is mounted and its first PRG starts (a real KERNAL is
// needed to get to READY; skipped without VICE). An image with no PRG is
// only mounted and says so.
func TestEmuStartDiskImage(t *testing.T) {
	if _, err := exec.LookPath("x64sc"); err != nil {
		t.Skip("no VICE (x64sc) on the PATH")
	}
	h := newHarness(t, "", nil)
	h.frame()
	dir := t.TempDir()
	// LDA #$2A, STA $0400, JMP * at $C000, behind another PRG that is second.
	w, err := disk.New(disk.Options{Name: "T", ID: "01"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Add("MAIN", disk.PRG, []byte{0x00, 0xC0, 0xA9, 0x2A, 0x8D, 0x00, 0x04, 0x4C, 0x05, 0xC0}); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("OTHER", disk.PRG, []byte{0x00, 0xC1, 0x60}); err != nil {
		t.Fatal(err)
	}
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "game.d64")
	if err := os.WriteFile(p, img, 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.emuStartProgram(p)
	t.Cleanup(h.s.emuShutdown)
	u := &h.s.emu
	deadline := time.Now().Add(20 * time.Second)
	for {
		h.frame()
		if u.sess != nil {
			got := make(chan uint16, 1)
			u.sess.Do(func(m *c64emu.Machine) { got <- m.Registers().PC })
			if pc := <-got; pc == 0xC005 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the program did not start (note %q, status %q)", u.note, h.s.status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if u.mountName != "game.d64" || !strings.Contains(h.s.status, "game.d64") {
		t.Fatalf("mounted %q, status %q", u.mountName, h.s.status)
	}
}

func TestEmuStartDiskImageWithoutProgram(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := newHarness(t, "", nil)
	t.Cleanup(h.s.emuShutdown)
	w, err := disk.New(disk.Options{Name: "T", ID: "01"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "empty.d64")
	if err := os.WriteFile(p, img, 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.emuStartProgram(p)
	if want := h.s.tr.TF("emu_disk_built", map[string]any{"Name": "empty.d64"}); h.s.status != want {
		t.Fatalf("status %q, want %q", h.s.status, want)
	}
	if h.s.emu.mountName != "empty.d64" {
		t.Fatalf("mounted %q", h.s.emu.mountName)
	}
}

func TestEmuF12LeavesTheScreen(t *testing.T) {
	h := newHarness(t, "", nil)
	u := &h.s.emu
	h.s.focus = false
	if !h.s.emuKey(key.Event{Name: key.NameF12, State: key.Press}) {
		t.Fatal("F12 not taken")
	}
	h.s.emuKey(key.Event{Name: key.NameF12, State: key.Release})
	if !u.pane.blurReq || !h.s.focus {
		t.Fatalf("focus not released: blur %v editor %v", u.pane.blurReq, h.s.focus)
	}
	if u.count != [8][8]int8{} || len(u.held) != 0 {
		t.Fatalf("F12 reached the C64: %v", u.count)
	}
	if _, ok := emuKeyMap[key.NameF12]; ok {
		t.Fatal("F12 is mapped to the C64")
	}
	// Esc is still RUN/STOP.
	h.s.emuKey(key.Event{Name: key.NameEscape, State: key.Press})
	if u.count[7][7] != 1 {
		t.Fatal("Esc is not RUN/STOP")
	}
	h.s.emuReleaseAll()
	found := false
	for _, f := range h.s.emuFilters() {
		if kf, ok := f.(key.Filter); ok && kf.Name == key.NameF12 {
			found = true
		}
	}
	if !found {
		t.Fatal("no F12 filter")
	}
}

// F12 on the focused screen goes through the real router: the window's own
// F12 binding (Go to Definition) must not take it, the editor gets the
// keyboard, and the next key reaches the editor and not the C64.
func TestEmuF12ReturnsTheKeyboardThroughTheRouter(t *testing.T) {
	h := ringHarness(t)
	s, u := h.s, &h.s.emu
	s.focus = true
	h.frame()
	h.typeText("y")
	if !strings.Contains(h.text(), "y") {
		t.Fatal("the harness editor takes no text")
	}
	u.visible = true
	u.pane.focusReq = true
	s.focus = false
	for range 4 {
		h.frame()
	}
	if !h.router.Source().Focused(&u.tag) {
		t.Fatal("the screen did not get the keyboard")
	}
	h.press(key.NameF12, 0)
	for range 3 {
		h.frame()
	}
	if h.router.Source().Focused(&u.tag) {
		t.Fatal("the screen still has the keyboard after F12")
	}
	if s.focus {
		t.Fatal("the editor's focus request was not served")
	}
	// Shift+F12 on the screen leaves it too.
	u.pane.focusReq = true
	for range 3 {
		h.frame()
	}
	h.press(key.NameF12, key.ModShift)
	for range 3 {
		h.frame()
	}
	if h.router.Source().Focused(&u.tag) {
		t.Fatal("Shift+F12 did not leave the screen")
	}
	// A key now goes to the editor, not to the C64.
	before := s.ed.Buf.Version()
	h.typeText("x")
	if s.ed.Buf.Version() == before {
		t.Fatal("typing after F12 did not reach the editor")
	}
	if u.count != [8][8]int8{} {
		t.Fatalf("a key reached the C64: %v", u.count)
	}
}

// F1 to F8, with and without Shift, reach the C64 through the real router
// while the screen has the keyboard, and no IDE command runs; with the
// keyboard in the editor the same keys run their commands.
func TestEmuFKeysReachTheC64ThroughTheRouter(t *testing.T) {
	h := ringHarness(t)
	s, u := h.s, &h.s.emu
	var ran []ide.Command
	cmdOf := func(n key.Name, mods key.Modifiers) (ide.Command, bool) {
		return s.keymap.Match(key.Event{Name: n, Modifiers: mods, State: key.Press})
	}
	for _, n := range []key.Name{key.NameF1, key.NameF2, key.NameF3, key.NameF4, key.NameF5, key.NameF6, key.NameF7, key.NameF8} {
		for _, m := range []key.Modifiers{0, key.ModShift} {
			if c, ok := cmdOf(n, m); ok {
				s.disp.On(c, func() { ran = append(ran, c) })
			}
		}
	}
	s.focus = true
	for range 3 {
		h.frame()
	}
	// In the editor the keys keep their commands (the test would prove
	// nothing otherwise).
	h.press(key.NameF5, 0)
	if len(ran) == 0 {
		t.Fatal("F5 runs no IDE command with the keyboard in the editor")
	}
	ran = nil
	u.visible = true
	u.pane.focusReq = true
	s.focus = false
	for range 4 {
		h.frame()
	}
	if !h.router.Source().Focused(&u.tag) {
		t.Fatal("the screen did not get the keyboard")
	}
	// The matrix position of each F key: F1 is (0,4), F3 (0,5), F5 (0,6),
	// F7 (0,3); F2, F4, F6, F8 are the same with SHIFT (1,7).
	cols := map[key.Name]int8{key.NameF1: 4, key.NameF2: 4, key.NameF3: 5, key.NameF4: 5, key.NameF5: 6, key.NameF6: 6, key.NameF7: 3, key.NameF8: 3}
	for n, col := range cols {
		for _, m := range []key.Modifiers{0, key.ModShift} {
			h.press(n, m)
			if u.count[0][col] != 1 {
				t.Errorf("%s with %v did not reach the C64: %v", n, m, u.count)
			}
			h.router.Queue(key.Event{Name: n, Modifiers: m, State: key.Release})
			h.frame()
			h.frame()
			if u.count != [8][8]int8{} {
				t.Errorf("%s with %v left keys down: %v", n, m, u.count)
				u.count = [8][8]int8{}
				u.held = nil
			}
		}
	}
	if len(ran) != 0 {
		t.Fatalf("IDE commands ran while the C64 had the keyboard: %v", ran)
	}
	if !h.router.Source().Focused(&u.tag) {
		t.Fatal("the screen lost the keyboard")
	}
}

// The window's filters keep what the C64 does not take: Cmd on a Mac, Ctrl
// on Windows and Linux, and the key that gives the keyboard back is the
// screen's.
func TestEmuTakesKeys(t *testing.T) {
	for _, c := range []struct {
		f    key.Filter
		want bool
	}{
		{key.Filter{Name: key.NameF1}, true},
		{key.Filter{Name: key.NameF8, Required: key.ModShift}, true},
		{key.Filter{Name: key.NameF12, Required: key.ModCommand}, true},
		{key.Filter{Name: "S", Required: key.ModCommand}, false},
		{key.Filter{Name: "S", Required: key.ModCommand | key.ModShift}, false},
		{key.Filter{Name: key.NameF5, Required: key.ModCommand}, false},
		{key.Filter{Name: key.NameF5, Required: key.ModSuper}, false},
		{key.Filter{Name: "Z", Required: key.ModShortcut}, false},
		{key.Filter{Name: key.NameTab, Required: key.ModCtrl}, false},
		{key.Filter{Name: "NoSuchKey"}, false},
	} {
		if got := emuTakes(c.f); got != c.want {
			t.Errorf("%+v: %v, want %v", c.f, got, c.want)
		}
	}
}

// The run-in-emulator key goes through the real router to its command, with
// the modifiers a Mac sends.
func TestEmuRunKeyReachesItsCommand(t *testing.T) {
	h := newHarness(t, "", nil)
	var n int
	h.s.disp.On(ide.CmdRunBuiltin, func() { n++ })
	bs := h.s.keymap.Keys(ide.CmdRunBuiltin)
	if len(bs) == 0 {
		t.Fatal("no key for the command")
	}
	h.press(bs[0].Name, bs[0].Modifiers)
	if n != 1 {
		t.Fatalf("the command ran %d times for %s", n, h.s.keymap.Format(bs[0].Name, bs[0].Modifiers))
	}
}

// The status line says how to leave the C64 screen while it has the keyboard,
// and never hides a real message (audit 59, R59-R4).
func TestEmuKeysHintInStatusLine(t *testing.T) {
	h := newHarness(t, "", nil)
	h.frame()
	k := bytes.Repeat([]byte{0xEA}, c64emu.KernalSize) // not a real ROM: only runs NOPs
	set, err := c64emu.NewROMSet(k, make([]byte, c64emu.BasicSize), make([]byte, c64emu.ChargenSize))
	if err != nil {
		t.Fatal(err)
	}
	sess, err := emu.NewSession(emu.Config{ROMs: set}, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sess.Close)
	u := &h.s.emu
	u.sess, u.visible = sess, true
	sess.SetPaused(false)
	u.pane.hasFocus = false
	if got := h.s.emuKeysHint(""); got != "" {
		t.Errorf("hint without the keyboard: %q", got)
	}
	u.pane.hasFocus = true
	want := h.s.tr.T("emu_has_keys")
	if got := h.s.emuKeysHint(""); got != want {
		t.Errorf("hint %q, want %q", got, want)
	}
	if got := h.s.emuKeysHint("Saved"); got != "Saved" {
		t.Errorf("a message was replaced: %q", got)
	}
	u.visible = false
	if got := h.s.emuKeysHint(""); got != "" {
		t.Errorf("hint with the panel hidden: %q", got)
	}
}

func TestEmuSymbolicKeys(t *testing.T) {
	h := newHarness(t, "", nil)
	u := &h.s.emu
	u.symTest = true
	ev := func(n key.Name, st key.State, m key.Modifiers) {
		h.s.emuKey(key.Event{Name: n, State: st, Modifiers: m})
	}
	// Character keys and Shift are the typed text's, not the matrix's.
	ev(key.NameShift, key.Press, key.ModShift)
	ev("2", key.Press, key.ModShift)
	ev("2", key.Release, key.ModShift)
	ev("A", key.Press, 0)
	ev("A", key.Release, 0)
	ev(key.NameShift, key.Release, 0)
	if u.count != [8][8]int8{} || len(u.held) != 0 {
		t.Fatalf("symbolic text keys reached the matrix: %v", u.count)
	}
	// Return with Shift is SHIFT+RETURN; both go when it is released, even
	// if Shift was let go first.
	ev(key.NameReturn, key.Press, key.ModShift)
	if u.count[0][1] != 1 || u.count[1][7] != 1 {
		t.Fatalf("shift+return: %v", u.count)
	}
	ev(key.NameReturn, key.Release, 0)
	if u.count != [8][8]int8{} {
		t.Fatalf("keys left down: %v", u.count)
	}
	// Special keys stay positional: Home, F1, Left (SHIFT+CRSR right).
	ev(key.NameHome, key.Press, 0)
	ev(key.NameF1, key.Press, 0)
	ev(key.NameLeftArrow, key.Press, 0)
	if u.count[6][3] != 1 || u.count[0][4] != 1 || u.count[0][2] != 1 || u.count[1][7] != 1 {
		t.Fatalf("specials: %v", u.count)
	}
	h.s.emuReleaseAll()
	// C= with a key is positional: C=+1 swaps the colour.
	cm := emuKeyMods &^ key.ModShift
	ev(emuCommodore, key.Press, cm)
	ev("1", key.Press, cm)
	if u.count[7][0] != 1 || u.count[7][5] != 1 {
		t.Fatalf("C=+1: %v", u.count)
	}
	h.s.emuText("1") // the text of that chord is not typed again (no session: nothing to check, but no panic)
	ev("1", key.Release, cm)
	ev(emuCommodore, key.Release, 0)
	if u.count != [8][8]int8{} {
		t.Fatalf("keys left down: %v", u.count)
	}
	// Characters without a C64 key, and control characters, queue nothing and
	// leave nothing down.
	h.s.emuText("ąęłóżź€\\|~{}`\r\n\t\uF700")
	if u.count != [8][8]int8{} {
		t.Fatal(u.count)
	}
}

func TestEmuPositionalKeepsTextKeys(t *testing.T) {
	h := newHarness(t, "", nil)
	u := &h.s.emu
	if h.s.emuSymbolic() {
		t.Fatal("symbolic is the default")
	}
	h.s.emuKey(key.Event{Name: key.NameShift, State: key.Press})
	h.s.emuKey(key.Event{Name: "2", State: key.Press, Modifiers: key.ModShift})
	if u.count[1][7] != 1 || u.count[7][3] != 1 {
		t.Fatalf("positional shift+2: %v", u.count)
	}
	h.s.emuReleaseAll()
}

// useEmuOS builds the key mapping of another OS for a test.
func useEmuOS(t *testing.T, goos string) {
	t.Helper()
	g, c, m, k := emuGOOS, emuCommodore, emuKeyMods, emuKeyMap
	emuGOOS, emuCommodore, emuKeyMods, emuKeyMap = goos, emuCommodoreFor(goos), emuKeyModsFor(goos), buildEmuKeyMap(goos)
	t.Cleanup(func() { emuGOOS, emuCommodore, emuKeyMods, emuKeyMap = g, c, m, k })
}

// TestEmuCommodorePerOS: C= is Ctrl on a Mac and Alt on Windows and Linux,
// CTRL is Tab everywhere, and the host key that is not C= is not the C64's.
func TestEmuCommodorePerOS(t *testing.T) {
	for _, c := range []struct {
		goos      string
		cbm, free key.Name
	}{
		{"darwin", key.NameCtrl, key.NameAlt},
		{"windows", key.NameAlt, key.NameCtrl},
		{"linux", key.NameAlt, key.NameCtrl},
	} {
		useEmuOS(t, c.goos)
		if ps := emuKeyMap[c.cbm]; len(ps) != 1 || ps[0] != (emuPos{7, 5}) {
			t.Errorf("%s: %q is %v, want C=", c.goos, c.cbm, ps)
		}
		if _, ok := emuKeyMap[c.free]; ok {
			t.Errorf("%s: %q is mapped", c.goos, c.free)
		}
		if ps := emuKeyMap[key.NameTab]; len(ps) != 1 || ps[0] != (emuPos{7, 2}) {
			t.Errorf("%s: Tab is %v, want CTRL", c.goos, ps)
		}
	}
	useEmuOS(t, "windows")
	if emuTakes(key.Filter{Name: "S", Required: key.ModCtrl}) {
		t.Error("windows: Ctrl+S is the C64's")
	}
	if !emuTakes(key.Filter{Name: "1", Required: key.ModAlt}) {
		t.Error("windows: Alt+1 is not the C64's")
	}
}

// TestEmuColourChordPerOS: C=+1 holds C= and 1 in both mappings, on every OS.
func TestEmuColourChordPerOS(t *testing.T) {
	for _, goos := range []string{"darwin", "windows", "linux"} {
		for _, sym := range []bool{false, true} {
			useEmuOS(t, goos)
			h := newHarness(t, "", nil)
			u := &h.s.emu
			u.symTest = sym
			cm := emuKeyMods &^ key.ModShift
			h.s.emuKey(key.Event{Name: emuCommodore, State: key.Press, Modifiers: cm})
			h.s.emuKey(key.Event{Name: "1", State: key.Press, Modifiers: cm})
			if u.count[7][5] != 1 || u.count[7][0] != 1 {
				t.Errorf("%s symbolic=%v: C=+1: %v", goos, sym, u.count)
			}
			h.s.emuReleaseAll()
		}
	}
}

// TestEmuAltGrIsText: on Windows AltGr is Ctrl+Alt; it is no C= chord, so the
// character it types (a Polish letter, a German @) is not held as C=.
func TestEmuAltGrIsText(t *testing.T) {
	useEmuOS(t, "windows")
	h := newHarness(t, "", nil)
	u := &h.s.emu
	u.symTest = true
	ag := key.ModCtrl | key.ModAlt
	ev := func(n key.Name, st key.State, m key.Modifiers) {
		h.s.emuKey(key.Event{Name: n, State: st, Modifiers: m})
	}
	ev(key.NameAlt, key.Press, ag)
	ev("Q", key.Press, ag) // AltGr+Q is @ on a German layout
	if u.count != [8][8]int8{} || len(u.held) != 0 {
		t.Fatalf("AltGr reached the matrix: %v", u.count)
	}
	h.s.emuText("@") // the typed text is not blocked (no session: no panic)
	ev("Q", key.Release, ag)
	ev(key.NameAlt, key.Release, 0)
	if u.count != [8][8]int8{} {
		t.Fatalf("keys left down: %v", u.count)
	}
	// A plain Alt is still C=.
	ev(key.NameAlt, key.Press, key.ModAlt)
	if u.count[7][5] != 1 {
		t.Fatalf("Alt is not C=: %v", u.count)
	}
	h.s.emuReleaseAll()
	// On a Mac Ctrl+Alt is not AltGr.
	useEmuOS(t, "darwin")
	if emuAltGr(ag) {
		t.Error("darwin: Ctrl+Alt is AltGr")
	}
}
