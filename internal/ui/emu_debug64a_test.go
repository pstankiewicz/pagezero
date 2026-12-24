package ui

import (
	"os"
	"path/filepath"
	"testing"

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
