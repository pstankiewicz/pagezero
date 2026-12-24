package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// R64A-B1, R64A-B2: under the built-in debugger the panel's Run/Pause is the
// debugger's Continue/Pause (one "machine stopped"), the toolbar says the
// debugger holds the machine, the panel's Reset moves the debugger's stop to
// the reset vector, and Build and Run in the built-in emulator waits for the
// end of the debug session.
func TestBuiltinDebugPanelPauseResetAndRun(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"main.asm\"]\n",
		"main.asm":      "*=$1000\nstart ldx #0\nloop inx\n stx $2000\n jmp loop\n",
	})
	deps, _ := fakeDeps(t, true)
	h := newHarness(t, filepath.Join(root, "main.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	s := h.s
	t.Cleanup(s.emuShutdown)
	s.ctl.ToggleBreakpoint(s.relPath(s.cur), 4) // stx $2000
	s.runCommand(ide.CmdDebugBuiltin)
	h.waitFor("session", func() bool {
		return s.dbgStatus.Active && s.dbgStatus.Builtin && s.ctl.Status().Kind == ide.KindRunning
	})
	prg, err := os.ReadFile(s.ctl.Status().Result.Output)
	if err != nil {
		t.Fatal(err)
	}
	s.emu.sess.Do(func(m *c64emu.Machine) {
		if _, _, err := m.LoadPRG(prg); err != nil {
			t.Error(err)
		}
		r := m.Registers()
		r.PC = 0x1000
		m.SetRegisters(r)
	})
	h.waitFor("breakpoint", func() bool {
		st := s.dbgStatus
		return st.Stopped() && st.Stop != nil && st.Stop.Reason == debugger.ReasonBreakpoint
	})
	sess := s.emu.sess
	if got := s.emuStateText(); got != s.tr.T("emu_held") {
		t.Fatalf("state %q while the debugger holds the machine", got)
	}
	// Build and Run in the built-in emulator is refused with the reason.
	if on, _ := s.cmdState(ide.CmdRunBuiltin); on {
		t.Fatal("Build and Run in Built-in is on during the built-in debug session")
	}
	if r := s.cmdDisabledReason(ide.CmdRunBuiltin); r != s.tr.T("why_emu_debugging") {
		t.Fatalf("reason %q", r)
	}
	// The panel's Run continues the debugger: the breakpoint hits again.
	s.runCommand(ide.CmdEmuPause)
	h.waitFor("second hit", func() bool {
		st := s.dbgStatus
		return st.Stopped() && st.Stop != nil && st.Stop.Reason == debugger.ReasonBreakpoint && st.Stop.Registers.X == 2
	})
	s.ctl.ToggleBreakpoint(s.relPath(s.cur), 4) // off: the program runs on
	s.runCommand(ide.CmdEmuPause)
	var f0 uint64
	lastX := uint8(2)
	h.waitFor("running", func() bool {
		st := s.dbgStatus
		if st.Stopped() && st.Stop != nil && st.Stop.Reason == debugger.ReasonBreakpoint && st.Stop.Registers.X > lastX && sess.Held() {
			lastX = st.Stop.Registers.X
			s.runCommand(ide.CmdEmuPause) // the removal had not reached the machine yet
			return false
		}
		if !st.Active || st.Stopped() || sess.Held() {
			return false
		}
		if f0 == 0 {
			f0 = sess.Frames() + 1
		}
		return sess.Frames() > f0+2
	})
	if sess.Paused() {
		t.Fatal("the panel's pause flag is set")
	}
	// The panel's Pause pauses the debugger.
	s.runCommand(ide.CmdEmuPause)
	h.waitFor("paused in the debugger", func() bool {
		st := s.dbgStatus
		return st.Stopped() && st.Stop != nil && st.Stop.Reason == debugger.ReasonPause && sess.Held()
	})
	if sess.Paused() {
		t.Fatal("the panel paused the machine behind the debugger")
	}
	// The panel's Reset is seen by the debugger.
	s.runCommand(ide.CmdEmuReset)
	h.waitFor("stop at the reset vector", func() bool {
		st := s.dbgStatus
		return st.Stopped() && st.Stop != nil && st.Stop.Reason == debugger.ReasonOther
	})
	if pc := s.dbgStatus.Stop.PC; pc >= 0x1000 && pc < 0x1010 {
		t.Fatalf("the stop is still in the program: $%04x", pc)
	}
}

// R64A-B3: a C64 key released while an IDE modifier (Cmd, Ctrl, Alt) is down
// is released; through the real router with the screen focused. The window
// losing the focus releases every key too.
func TestEmuKeyReleasedWithIDEModifier(t *testing.T) {
	for _, mod := range []key.Modifiers{key.ModCommand, key.ModCtrl, key.ModAlt, key.ModCtrl | key.ModAlt, key.ModSuper} {
		h := ringHarness(t)
		s, u := h.s, &h.s.emu
		u.visible = true
		u.pane.focusReq = true
		s.focus = false
		for range 4 {
			h.frame()
		}
		if !h.router.Source().Focused(&u.tag) {
			t.Fatal("the screen did not get the keyboard")
		}
		h.press("A", 0)
		if u.count[1][2] != 1 {
			t.Fatalf("A did not reach the C64: %v", u.count)
		}
		h.router.Queue(key.Event{Name: "A", Modifiers: mod, State: key.Release})
		h.frame()
		h.frame()
		if len(u.held) != 0 || u.count[1][2] != 0 {
			t.Errorf("A released with %v stays down: held %v count %d", mod, u.held, u.count[1][2])
		}
	}
}

func TestEmuJoystickReleasedWithIDEModifier(t *testing.T) {
	h := ringHarness(t)
	s, u := h.s, &h.s.emu
	u.visible = true
	u.pane.focusReq = true
	u.joyPort = 2
	s.focus = false
	for range 4 {
		h.frame()
	}
	var name key.Name
	for n := range emuJoyKeys {
		name = n
		break
	}
	h.press(name, 0)
	if u.joy == 0 {
		t.Fatalf("%s did not move the joystick", name)
	}
	h.router.Queue(key.Event{Name: name, Modifiers: key.ModCommand | key.ModCtrl, State: key.Release})
	h.frame()
	h.frame()
	if u.joy != 0 {
		t.Fatalf("the joystick stays at %02x", u.joy)
	}
}

// R64A-P4: the program and disk image files are read off the UI goroutine:
// the call returns at once with "Reading ..." in the status line, and the
// file is used when the read is back.
func TestEmuFilesReadOffTheUIThread(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := newHarness(t, "", nil)
	t.Cleanup(h.s.emuShutdown)
	dir := t.TempDir()
	prg := filepath.Join(dir, "main.prg")
	if err := os.WriteFile(prg, []byte{0x00, 0xC0, 0x60}, 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.emuStartProgram(prg)
	if want := h.s.tr.TF("emu_reading", map[string]any{"Name": "main.prg"}); h.s.status != want {
		t.Fatalf("status %q, want %q", h.s.status, want)
	}
	if h.s.emu.mountName != "" {
		t.Fatal("the program was used before it was read")
	}
	h.waitFor("the program started", func() bool { return h.s.emu.mountName == "main.prg" })
	// A missing image says so once its read is back.
	h.s.emuMountImageFile(filepath.Join(dir, "gone.d64"))
	h.waitFor("the error", func() bool {
		return strings.Contains(h.s.status, "gone.d64") && h.s.status != h.s.tr.TF("emu_reading", map[string]any{"Name": "gone.d64"})
	})
}
