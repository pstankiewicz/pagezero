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
