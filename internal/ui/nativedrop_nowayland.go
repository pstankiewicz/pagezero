//go:build linux && !android && cgo && nowayland

package ui

import "gioui.org/app"

// wlDropListen does nothing in a build without Wayland (tag nowayland).
func wlDropListen(app.WaylandViewEvent, func([]string)) {}
