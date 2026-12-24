package ui

import (
	"image"
	"time"

	"gioui.org/app"

	"pagezero/internal/ide"
)

// winState follows the size, the mode and the position of the IDE window,
// so the next start opens it the same way (R65E-R1). The position comes
// from PageZero's Gio patch (third_party/gioui.org/PAGEZERO.md); Wayland has
// none, so there only the size and the mode are kept.
type winState struct {
	w, h    int // the windowed size in dp; 0 until known
	mode    app.WindowMode
	known   bool
	pxPerDp float32 // the scale of the last frame
	bench   bool    // a bench run keeps the fixed size and position

	// frame and area are the outer frame of the windowed window and the
	// work area of its screen, in screen coordinates; placed once known.
	frame, area image.Rectangle
	placed      bool
}

// windowSeen takes in a configuration of the window. The size is kept only
// while the window is windowed, so a maximised window remembers the size it
// goes back to.
func (s *state) windowSeen(c app.Config, pxPerDp float32) {
	s.win.mode = c.Mode
	if c.Mode == app.Minimized {
		return
	}
	s.win.known = true
	if c.Mode != app.Windowed || pxPerDp <= 0 || c.Size.X <= 0 || c.Size.Y <= 0 {
		return
	}
	s.win.w = int(float32(c.Size.X)/pxPerDp + 0.5)
	s.win.h = int(float32(c.Size.Y)/pxPerDp + 0.5)
}

// windowPlaced takes in where the window is (app.Window.Placement). Like the
// size, the frame is kept only while the window is windowed, so a maximised
// window remembers the rectangle it goes back to.
func (s *state) windowPlaced(p app.Placement, ok bool) {
	if s.win.bench || !ok || s.win.mode != app.Windowed || p.Frame.Empty() {
		return
	}
	s.win.frame, s.win.area, s.win.placed = p.Frame, p.WorkArea, true
}

// windowStore puts what windowSeen learnt into the session (saveSession
// calls it before writing).
func (s *state) windowStore() {
	if s.win.bench || !s.win.known || s.sess == nil {
		return
	}
	ws := &ide.WindowState{W: s.win.w, H: s.win.h}
	old := s.sess.Window
	if ws.W == 0 && old != nil {
		ws.W, ws.H = old.W, old.H // opened maximised and never windowed
	}
	if s.win.placed {
		ws.Frame, ws.WorkArea = ide.NewScreenRect(s.win.frame), ide.NewScreenRect(s.win.area)
	} else if old != nil {
		// Never windowed, or no positions (Wayland): the last known place.
		ws.Frame, ws.WorkArea = old.Frame, old.WorkArea
	}
	switch s.win.mode {
	case app.Maximized:
		ws.Mode = ide.WindowMaximized
	case app.Fullscreen:
		ws.Mode = ide.WindowFullscreen
	}
	if ws.W == 0 && ws.Mode == "" {
		return
	}
	s.sess.Window = ws
}

// windowRestore is the size (dp) and the mode to open the window with.
func (s *state) windowRestore() (w, h int, mode app.WindowMode) {
	if s.win.bench || s.sess == nil {
		return windowWidthDp, windowHeightDp, app.Windowed
	}
	w, h, m := ide.ClampWindow(s.sess.Window, windowWidthDp, windowHeightDp, windowMinWidthDp, windowMinHeightDp)
	switch m {
	case ide.WindowMaximized:
		mode = app.Maximized
	case ide.WindowFullscreen:
		mode = app.Fullscreen
	}
	return w, h, mode
}

// windowPosition is where to open the window: the saved frame's top-left
// corner moved onto a work area of the screens now, or false to leave it to
// the system. workAreas is called only when there is a frame to check.
func (s *state) windowPosition(workAreas func() []image.Rectangle) (image.Point, bool) {
	if s.win.bench || s.sess == nil || s.sess.Window == nil || s.sess.Window.Frame == nil {
		return image.Point{}, false
	}
	return ide.PlaceWindow(s.sess.Window, workAreas())
}

// windowRead asks the window where it is. Gio has no event for a move, so
// it is asked on every configuration change (focus too) and when the window
// is closing. Not in bench runs.
func (s *state) windowRead(w *app.Window) {
	if s.win.bench {
		return
	}
	s.windowPlaced(w.Placement())
}

// exitCleanup is the work every way of leaving does: the window position is
// read (macOS has no move event, and its Quit never sends a ClosingEvent),
// the settings and the history are written, the session is saved and the
// run folders are removed. It runs once: the macOS quit path calls it, and
// the DestroyEvent that may follow finds it done (R67A-P2).
func (s *state) exitCleanup() {
	if s.exitDone {
		return
	}
	s.exitDone = true
	if s.readPlacement != nil {
		s.readPlacement()
	}
	s.settingsFlush(time.Second)
	s.histFlush(time.Second)
	s.saveSession()
	s.cleanRunDir()
	s.cleanEncRunDir()
}
