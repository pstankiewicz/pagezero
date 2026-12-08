//go:build !darwin || ios

package ui

import "gioui.org/io/event"

// nativeMenuListen returns no backend: the menus are drawn in the window
// everywhere but on macOS.
func nativeMenuListen(event.Event) nmBackend { return nil }
