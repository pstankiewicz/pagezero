//go:build linux && !android && cgo

package ui

import (
	"gioui.org/app"
	"gioui.org/io/event"
)

// nativeDropListen hands the view event of an X11 or a Wayland window to the
// drop target of that system (nativedrop_x11.go, nativedrop_wayland.go). With
// the nox11 or nowayland build tag the part is left out (nativedrop_off.go).
func nativeDropListen(ev event.Event, deliver func([]string)) {
	switch v := ev.(type) {
	case app.X11ViewEvent:
		x11DropListen(v, deliver)
	case app.WaylandViewEvent:
		wlDropListen(v, deliver)
	}
}
