package ui

import (
	"gioui.org/app"

	"pagezero/internal/ide"
)

// winState follows the size and the mode of the IDE window, so the next
// start opens it the same way (R65E-R1). Gio has no API for the window's
// position or the screens, so only the size and the mode are kept.
type winState struct {
	w, h    int // the windowed size in dp; 0 until known
	mode    app.WindowMode
	known   bool
	pxPerDp float32 // the scale of the last frame
	bench   bool    // a bench run keeps the fixed size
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

// windowStore puts what windowSeen learnt into the session (saveSession
// calls it before writing).
func (s *state) windowStore() {
	if s.win.bench || !s.win.known || s.sess == nil {
		return
	}
	ws := &ide.WindowState{W: s.win.w, H: s.win.h}
	if old := s.sess.Window; ws.W == 0 && old != nil {
		ws.W, ws.H = old.W, old.H // opened maximised and never windowed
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
