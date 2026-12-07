//go:build !(darwin && !ios) && !windows && !(linux && !android && !nox11 && cgo)

package ui

import "gioui.org/io/event"

// nativeDropListen does nothing here: Wayland, mobile and web have no drop
// target to register (see docs/notes/gio-drag-drop.md).
func nativeDropListen(event.Event, func([]string)) {}
