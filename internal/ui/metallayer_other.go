//go:build !darwin || ios

package ui

import "gioui.org/io/event"

func limitDrawables(event.Event) {}
