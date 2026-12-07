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
	exitMu.Lock()
	fs := exitFuncs
	exitFuncs = nil
	exitMu.Unlock()
	for _, f := range fs {
		f()
	}
	os.Exit(code)
}
