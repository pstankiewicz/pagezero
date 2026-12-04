package ui

import (
	"fmt"
	"io"
	"time"
)

// noDisplayMsg is printed once when WaitForDisplay has to wait.
const noDisplayMsg = "no active display (all displays asleep or none connected); waiting for one"

// displayPoll is the pause between two probes while waiting for a display.
const displayPoll = time.Second

// displayLinkOK and displaySleep are replaced by tests.
var (
	displayLinkOK = nativeDisplayLinkOK
	displaySleep  = time.Sleep
)

// WaitForDisplay returns when a window can be opened. It exists for macOS:
// when Gio cannot create its display link (no active display) it releases
// the half-built native view, whose dealloc calls back into Go with a handle
// that was never set, and the process dies with "panic: runtime/cgo: misuse
// of an invalid Handle" (see docs/notes/gio-macos-handle-panic.md). So the
// probe runs first; while it fails, the message goes once to out and the
// probe is repeated every second. A GUI launch while the displays sleep thus
// opens its window as soon as a display wakes up. On other systems it
// returns at once.
func WaitForDisplay(out io.Writer) {
	announced := false
	for !displayLinkOK() {
		if !announced {
			fmt.Fprintln(out, "pagezero:", noDisplayMsg)
			announced = true
		}
		displaySleep(displayPoll)
	}
}
