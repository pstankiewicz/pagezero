// SPDX-License-Identifier: Unlicense OR MIT

//go:build windows

package windows

import (
	"sync"
	"syscall"
	"unsafe"
)

// The monitor list of the PageZero window placement patch.

const MONITOR_DEFAULTTONEAREST = 2

var _EnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")

var monitors struct {
	sync.Mutex
	cb    uintptr // the EnumDisplayMonitors callback, made once
	areas []Rect
}

// maxMonitors bounds the list MonitorWorkAreas returns.
const maxMonitors = 64

// MonitorWorkAreas lists the work areas of the monitors, in the coordinates
// of the calling thread's DPI awareness.
func MonitorWorkAreas() []Rect {
	monitors.Lock()
	defer monitors.Unlock()
	if monitors.cb == 0 {
		// Callbacks are never freed, so there is only one.
		monitors.cb = syscall.NewCallback(func(monitor, hdc, rect, data uintptr) uintptr {
			var mi MonitorInfo
			mi.cbSize = uint32(unsafe.Sizeof(mi))
			if r, _, _ := _GetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&mi))); r != 0 && len(monitors.areas) < maxMonitors {
				monitors.areas = append(monitors.areas, mi.WorkArea)
			}
			return 1 // go on
		})
	}
	monitors.areas = nil
	_EnumDisplayMonitors.Call(0, 0, monitors.cb, 0)
	areas := monitors.areas
	monitors.areas = nil
	return areas
}
