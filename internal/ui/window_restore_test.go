package ui

import (
	"image"
	"testing"

	"gioui.org/app"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// R65E-R1: the window remembers its windowed size (in dp) and whether it was
// maximised or full screen; a maximised window keeps the size it had before.
// The real restore through the window system cannot run headless.
func TestWindowSizeIsRememberedAndRestored(t *testing.T) {
	tr, _ := i18n.New("en")
	s := newState(Options{Tr: tr}, func() {})
	if w, h, mode := s.windowRestore(); w != windowWidthDp || h != windowHeightDp || mode != app.Windowed {
		t.Fatalf("first start: %d %d %v", w, h, mode)
	}
	s.windowSeen(app.Config{Size: image.Pt(2400, 1600), Mode: app.Windowed}, 2)
	s.windowSeen(app.Config{Size: image.Pt(5000, 3000), Mode: app.Maximized}, 2)
	s.windowStore()
	if got := s.sess.Window; got == nil || got.W != 1200 || got.H != 800 || got.Mode != ide.WindowMaximized {
		t.Fatalf("stored %+v", got)
	}
	s2 := newState(Options{Tr: tr}, func() {})
	s2.sess.Window = s.sess.Window
	if w, h, mode := s2.windowRestore(); w != 1200 || h != 800 || mode != app.Maximized {
		t.Fatalf("restored %d %d %v", w, h, mode)
	}
	// Bench runs keep the fixed size.
	s3 := newState(Options{Tr: tr, Bench: &Bench{}}, func() {})
	s3.sess.Window = s.sess.Window
	if w, h, mode := s3.windowRestore(); w != windowWidthDp || h != windowHeightDp || mode != app.Windowed {
		t.Fatalf("bench %d %d %v", w, h, mode)
	}
}
