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

// Owner, 2026-12-24: the position comes back too, only while windowed it is
// recorded, and only on a screen that is still there; bench runs and
// sessions without a frame do not even ask for the screens.
func TestWindowPositionIsRememberedAndRestored(t *testing.T) {
	tr, _ := i18n.New("en")
	s := newState(Options{Tr: tr}, func() {})
	asked := 0
	areas := func(a ...image.Rectangle) func() []image.Rectangle {
		return func() []image.Rectangle { asked++; return a }
	}
	if _, ok := s.windowPosition(areas(image.Rect(0, 0, 1920, 1080))); ok || asked != 0 {
		t.Fatalf("first start: placed, asked %d", asked)
	}
	left := image.Rect(-2560, 0, 0, 1400)
	s.windowSeen(app.Config{Size: image.Pt(2400, 1600), Mode: app.Windowed}, 2)
	s.windowPlaced(app.Placement{Frame: image.Rect(-2400, 100, -1200, 928), WorkArea: left}, true)
	s.windowSeen(app.Config{Size: image.Pt(5000, 2800), Mode: app.Maximized}, 2)
	s.windowPlaced(app.Placement{Frame: left, WorkArea: left}, true) // maximised: not kept
	s.windowPlaced(app.Placement{}, false)                           // Wayland: nothing
	s.windowStore()
	got := s.sess.Window
	if got == nil || got.Frame.Rect() != image.Rect(-2400, 100, -1200, 928) || got.WorkArea.Rect() != left {
		t.Fatalf("stored %+v %+v", got.Frame, got.WorkArea)
	}

	s2 := newState(Options{Tr: tr}, func() {})
	s2.sess.Window = got
	if p, ok := s2.windowPosition(areas(image.Rect(0, 0, 1920, 1040), left)); !ok || p != image.Pt(-2400, 100) {
		t.Fatalf("restored %v %v", p, ok)
	}
	if _, ok := s2.windowPosition(areas(image.Rect(0, 0, 1920, 1040))); ok {
		t.Fatal("placed on a monitor that is gone")
	}
	// A start that never knows its place (Wayland) keeps the saved one.
	s2.windowSeen(app.Config{Size: image.Pt(1000, 700), Mode: app.Windowed}, 1)
	s2.windowStore()
	if s2.sess.Window.Frame.Rect() != got.Frame.Rect() {
		t.Fatalf("lost the frame: %+v", s2.sess.Window.Frame)
	}

	s3 := newState(Options{Tr: tr, Bench: &Bench{}}, func() {})
	s3.sess.Window = got
	asked = 0
	if _, ok := s3.windowPosition(areas(left)); ok || asked != 0 {
		t.Fatalf("bench placed, asked %d", asked)
	}
}
