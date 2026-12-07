package ui

// titleSync decides when a window title may be sent to the window system.
//
// On macOS every Gio Configure call (which w.Option makes) converts the
// stored pixel size to points with the scale of NSScreen.mainScreen, the
// screen of the key window. While the window is not focused, another
// display with a different scale can be the main one, and the window is
// then resized wrongly (twice as wide on a Retina screen). So a changed
// title waits until the window has focus.
type titleSync struct {
	applied string // last title sent to the window
	want    string // newest title wanted
	focused bool
}

// newTitleSync starts with the title already applied (it is set together
// with the size when the window is created).
func newTitleSync(title string) *titleSync {
	return &titleSync{applied: title, want: title}
}

// Want records the newest title and returns it with true if it must be
// applied now.
func (t *titleSync) Want(title string) (string, bool) {
	t.want = title
	return t.pending()
}

// Focus records a focus change and returns a waiting title with true if
// the window just gained focus.
func (t *titleSync) Focus(focused bool) (string, bool) {
	t.focused = focused
	return t.pending()
}

func (t *titleSync) pending() (string, bool) {
	if !t.focused || t.want == t.applied {
		return "", false
	}
	t.applied = t.want
	return t.applied, true
}
