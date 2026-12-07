//go:build linux && !android && cgo && nox11

package ui

import "gioui.org/app"

// x11DropListen does nothing in a build without X11 (tag nox11).
func x11DropListen(app.X11ViewEvent, func([]string)) {}
