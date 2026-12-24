// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"image"

	"gioui.org/unit"
)

// Placement is where a window is on the screens (PageZero patch, see
// PAGEZERO.md).
//
// The coordinates are the platform's own screen coordinates, x to the right
// and y down: points with the origin at the top-left corner of the main
// screen on macOS, physical pixels of the virtual screen on Windows (the
// process is per-monitor DPI aware) and pixels of the root window on X11.
// They are only meant to be compared with each other and given back to
// Position on the same platform.
type Placement struct {
	// Frame is the outer rectangle of the window, title bar and borders
	// included.
	Frame image.Rectangle
	// WorkArea is the usable area of the screen the window is on: without
	// the menu bar and the Dock, the taskbar or the panels.
	WorkArea image.Rectangle
}

// placer is implemented by the drivers that can tell where their window is.
// It is called on the window's thread.
type placer interface {
	placement() (Placement, bool)
}

// workAreasFn lists the work areas of the screens. The drivers that can place
// windows set it.
var workAreasFn func() []image.Rectangle

// WorkAreas lists the usable areas of the screens, in the coordinates of
// Placement. It is nil where windows cannot be placed (Wayland, mobile,
// browsers). On X11 without a window manager that publishes _NET_WORKAREA it
// is the root window, all monitors as one area.
//
// Call it before the window is created, not while handling a window event:
// on macOS it runs on the main thread and first waits for the application to
// finish launching.
func WorkAreas() []image.Rectangle {
	if workAreasFn == nil {
		return nil
	}
	return workAreasFn()
}

// Position sets the initial position of the window's outer top-left corner,
// in the coordinates of Placement. It counts only when the window is
// created, on macOS, Windows and X11; later calls and other platforms ignore
// it (a Wayland compositor alone places windows). A maximised or full screen
// window opens on the screen at that position and goes back to it.
func Position(x, y int) Option {
	return func(_ unit.Metric, cnf *Config) {
		cnf.position = image.Pt(x, y)
		cnf.positioned = true
	}
}

// Placement reports where the window is. It is false before the window
// exists and where the platform cannot tell (Wayland). It runs on the
// window's thread, so it may be called while handling an event; it must not
// be called after the DestroyEvent.
func (w *Window) Placement() (p Placement, ok bool) {
	if w.driver == nil {
		return Placement{}, false
	}
	d, can := w.driver.(placer)
	if !can {
		return Placement{}, false
	}
	w.Run(func() { p, ok = d.placement() })
	return p, ok
}
