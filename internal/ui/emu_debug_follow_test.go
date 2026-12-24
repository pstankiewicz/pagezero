package ui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

// chooseBuiltinTarget sets the run target to the built-in emulator through
// the selector's menu, as the user does.
func chooseBuiltinTarget(h *harness) {
	h.t.Helper()
	s := h.s
	s.cfg = &ide.UserConfig{Dir: h.t.TempDir()}
	for _, it := range s.targetMenuItems() {
		if it.label == "Built-in emulator" {
			it.act()
			h.waitFor("built-in saved", func() bool { return s.userSettings().Emulator.RunBuiltin() })
			return
		}
	}
	h.t.Fatal("no Built-in emulator item")
}

// Debug (F5) follows the run target: a plain C64 assembly project debugs on
// the built-in machine and VICE is not launched.
func TestDebugF5FollowsBuiltinRunTarget(t *testing.T) {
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
	chooseBuiltinTarget(h)
	s.debugOrContinue()
	h.waitFor("built-in session", func() bool {
		return s.dbgStatus.Active && s.dbgStatus.Builtin && s.ctl.Status().Kind == ide.KindRunning
	})
	if *launches != 0 {
		t.Fatalf("VICE was launched %d times", *launches)
	}
	if st := s.ctl.Status(); st.BuiltinWhy != nil {
		t.Fatalf("BuiltinWhy %v on a built-in run", st.BuiltinWhy)
	}
}

// What the built-in machine refuses (BASIC) goes to VICE, and the status line
// says why.
func TestDebugF5FallsBackToVICEWithReason(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         basicSrc,
	})
	deps, launches := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	s := h.s
	s.plainBasicDock = true
	t.Cleanup(s.emuShutdown)
	chooseBuiltinTarget(h)
	s.debugOrContinue()
	h.waitFor("VICE session", func() bool { return s.dbg != nil && !s.ctl.Status().Busy })
	if *launches != 1 {
		t.Fatalf("VICE launches: %d", *launches)
	}
	st := s.ctl.Status()
	if st.Builtin || s.dbgStatus.Builtin {
		t.Fatal("the session is on the built-in machine")
	}
	if st.BuiltinWhy == nil {
		t.Fatal("no reason for the fallback")
	}
	if !strings.Contains(s.status, "Debugging in VICE") || !strings.Contains(s.status, "BASIC") {
		t.Fatalf("status %q", s.status)
	}
}
