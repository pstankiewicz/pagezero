package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// Debug in Built-in Emulator: the program builds, the debugger attaches to
// the panel's machine, the dock opens and the breakpoint stops it. The ROMs
// are synthetic (their KERNAL never reaches READY), so the test puts the
// built program in memory and PC on it itself.
func TestBuiltinDebugOpensDockAndStopsAtBreakpoint(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"main.asm\"]\n",
		"main.asm":      "*=$1000\nstart ldx #0\nloop inx\n stx $2000\n jmp loop\n",
	})
	deps, launches := fakeDeps(t, true)
	h := newHarness(t, filepath.Join(root, "main.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	s := h.s
	t.Cleanup(s.emuShutdown)
	if on, _ := s.cmdState(ide.CmdDebugBuiltin); !on {
		t.Fatal("Debug in Built-in Emulator is off with a project")
	}
	s.ctl.ToggleBreakpoint(s.relPath(s.cur), 4) // stx $2000
	s.runCommand(ide.CmdDebugBuiltin)
	h.waitFor("session", func() bool {
		return s.dbgStatus.Active && s.dbgStatus.Builtin && s.ctl.Status().Kind == ide.KindRunning
	})
	if *launches != 0 {
		t.Fatalf("VICE was launched %d times", *launches)
	}
	if !s.emu.visible || s.dbg == nil || s.dbg.hidden {
		t.Fatalf("panel %v, dock %v", s.emu.visible, s.dbg)
	}
	out := s.ctl.Status().Result.Output
	prg, err := os.ReadFile(out)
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
	st := s.dbgStatus.Stop
	if st.PC != 0x1003 || !st.HasLine || st.Line != 4 || st.Registers.X != 1 {
		t.Fatalf("stop %+v", st)
	}
	// VICE-only tools say why they are off.
	if on, why := s.cmdState(ide.CmdSnapshotSave); on || why != whyBuiltin {
		t.Fatalf("snapshot save: %v %q", on, why)
	}
	if r := s.cmdDisabledReason(ide.CmdProfileStart); r != s.tr.T("why_builtin") {
		t.Fatalf("profiler reason %q", r)
	}
	// Step and continue go through the same dock commands.
	s.runCommand(ide.CmdStepInto)
	h.waitFor("step", func() bool {
		st := s.dbgStatus
		return st.Stopped() && st.Stop.Reason == debugger.ReasonStep
	})
	if s.dbgStatus.Stop.PC != 0x1006 {
		t.Fatalf("step to $%04x", s.dbgStatus.Stop.PC)
	}
	s.runCommand(ide.CmdContinue)
	h.waitFor("second hit", func() bool {
		st := s.dbgStatus
		return st.Stopped() && st.Stop.Reason == debugger.ReasonBreakpoint && st.Stop.Registers.X == 2
	})
	// Stop ends the session; the machine stays, paused.
	s.runCommand(ide.CmdStop)
	h.waitFor("ended", func() bool { return !s.dbgStatus.Active })
	deadline := time.Now().Add(5 * time.Second)
	for !s.emu.sess.Paused() && time.Now().Before(deadline) {
		h.frame()
	}
	if !s.emu.sess.Paused() {
		t.Fatal("the machine runs on after Stop")
	}
}
