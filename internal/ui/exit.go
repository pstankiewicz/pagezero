package ui

import (
	"os"
	"sync"
)

var (
	exitMu    sync.Mutex
	exitFuncs []func()
)

// AtExit registers f to run before the process exits through Exit.
func AtExit(f func()) {
	exitMu.Lock()
	exitFuncs = append(exitFuncs, f)
	exitMu.Unlock()
}

// Exit runs the AtExit functions and ends the process.
func Exit(code int) {
	runAtExit()
	os.Exit(code)
}

// runAtExit runs the AtExit functions; each runs once.
func runAtExit() {
	exitMu.Lock()
	fs := exitFuncs
	exitFuncs = nil
	exitMu.Unlock()
	for _, f := range fs {
		f()
	}
}

// shutdown ends every background worker of the window: the emulator and
// builds, the language server, audio, git, scripts and the checks of the
// Tools window. It runs once when the process exits and at the end of a test
// that built a window, and may be called again. Call it from the UI goroutine.
func (s *state) shutdown() {
	s.ctl.Shutdown()
	s.lspShutdown()
	s.sidShutdown()
	s.emuShutdown()
	s.gitPanelShutdown()
	s.scriptsShutdown()
	if x := &s.xt; x.done != nil {
		x.doneOnce.Do(func() { close(x.done) })
	}
}
