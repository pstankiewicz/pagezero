// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"image"
	"runtime"

	"gioui.org/app/internal/windows"
	"gioui.org/unit"
)

// The window placement of the PageZero patch, see placement.go.

func init() {
	workAreasFn = windowsWorkAreas
}

func rectFromWin(r windows.Rect) image.Rectangle {
	return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
}

// windowsWorkAreas lists the work areas of the monitors in physical pixels.
// The monitors are listed on a thread of its own that is per-monitor DPI
// aware like the window threads; it stays locked, so it ends with the
// goroutine and its DPI awareness is not reused.
func windowsWorkAreas() []image.Rectangle {
	ch := make(chan []windows.Rect, 1)
	go func() {
		runtime.LockOSThread()
		windows.SetThreadDpiAwarenessContext()
		ch <- windows.MonitorWorkAreas()
	}()
	var areas []image.Rectangle
	for _, r := range <-ch {
		if a := rectFromWin(r); !a.Empty() {
			areas = append(areas, a)
		}
	}
	return areas
}

func (w *window) placement() (Placement, bool) {
	if w.hwnd == 0 || windows.IsIconic(w.hwnd) {
		return Placement{}, false
	}
	r := windows.GetWindowRect(w.hwnd)
	p := Placement{Frame: rectFromWin(r)}
	if p.Frame.Empty() {
		return Placement{}, false
	}
	if mi, ok := windows.GetMonitorInfo(r, windows.MONITOR_DEFAULTTONEAREST); ok {
		p.WorkArea = rectFromWin(mi.WorkArea)
	}
	return p, true
}

// setInitialPosition moves the new, still hidden window to the position of
// the Position option, before Configure. The size is set there too, in the
// pixels of the monitor at the position, so a window that opens maximised
// goes back to that rectangle.
func (w *window) setInitialPosition(options []Option) {
	var cnf Config
	cnf.apply(unit.Metric{}, options)
	if !cnf.positioned {
		return
	}
	x, y := int32(cnf.position.X), int32(cnf.position.Y)
	windows.SetWindowPos(w.hwnd, 0, x, y, 0, 0, windows.SWP_NOSIZE|windows.SWP_NOZORDER|windows.SWP_NOACTIVATE)
	cnf.apply(configForDPI(windows.GetWindowDPI(w.hwnd)), options)
	if cnf.Size.X <= 0 || cnf.Size.Y <= 0 {
		return
	}
	r := windows.Rect{Right: int32(cnf.Size.X), Bottom: int32(cnf.Size.Y)}
	if cnf.Decorated {
		style := windows.GetWindowLong(w.hwnd, windows.GWL_STYLE)
		windows.AdjustWindowRectEx(&r, uint32(style), 0, dwExStyle)
	}
	windows.SetWindowPos(w.hwnd, 0, x, y, r.Right-r.Left, r.Bottom-r.Top, windows.SWP_NOZORDER|windows.SWP_NOACTIVATE)
}
