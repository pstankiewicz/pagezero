package ui

import "errors"

// ErrNoDisplay is returned by CheckDisplay when no window can be opened.
var ErrNoDisplay = errors.New("no active display (all displays asleep or none connected); cannot open a window")

// displayLinkOK is replaced by tests.
var displayLinkOK = nativeDisplayLinkOK

// CheckDisplay reports, before any window is created, whether a window can be
// opened at all. It exists for macOS: when Gio cannot create its display link
// (no active display) it releases the half-built native view, whose dealloc
// calls back into Go with a handle that was never set, and the process dies
// with "panic: runtime/cgo: misuse of an invalid Handle" instead of an error
// (see docs/notes/gio-macos-handle-panic.md). Checking first turns that into
// a plain error. On other systems it always succeeds.
func CheckDisplay() error {
	if !displayLinkOK() {
		return ErrNoDisplay
	}
	return nil
}
