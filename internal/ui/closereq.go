package ui

// Closing the window (the close button of the title bar, Alt+F4, the
// window manager's Close) asks about unsaved files like File > Exit.
//
// Gio sends a ClosingEvent first on macOS, Windows, X11 and Wayland, and the
// window stays when the application aborts it while handling the event. The
// question cannot wait in the handler, so a close with unsaved files is
// aborted and the question shown; Save All or Don't Save then closes the
// window for real (closeOK lets that close through), Cancel keeps it. A
// close that nothing stands in the way of goes ahead at once. Once the
// window is gone, Run returns and the process ends through Exit (session
// saved, VICE stopped); on macOS that also ends the application.

// closeRequested decides a close request of the window. It reports whether
// the close must be aborted.
func (s *state) closeRequested() (abort bool) {
	if s.closeOK || len(s.unsavedNames()) == 0 {
		return false
	}
	if s.modal != nil {
		// A question is open already (maybe this one): it decides.
		return true
	}
	s.closeMenus()
	s.askUnsaved(s.closeNow)
	if s.wake != nil {
		s.wake()
	}
	return true
}

// closeNow closes the window without asking again.
func (s *state) closeNow() {
	s.closeOK = true
	if s.closeWindow != nil {
		s.closeWindow()
	}
}
