package ide

import (
	"path/filepath"
	"testing"
)

// R65E-R1: the window size and mode are kept in the session and clamped on
// the way back.
func TestWindowStateClampAndStore(t *testing.T) {
	cases := []struct {
		in   *WindowState
		w, h int
		mode string
	}{
		{nil, 900, 600, ""},
		{&WindowState{W: 1200, H: 800}, 1200, 800, ""},
		{&WindowState{W: 100, H: 50}, 640, 480, ""},                      // below the minimum
		{&WindowState{W: 99999, H: 99999}, MaxWindowDp, MaxWindowDp, ""}, // a monitor that is gone
		{&WindowState{W: -5, H: 700}, 900, 600, ""},                      // damaged: the defaults
		{&WindowState{W: 1000, H: 700, Mode: WindowMaximized}, 1000, 700, WindowMaximized},
		{&WindowState{W: 1000, H: 700, Mode: WindowFullscreen}, 1000, 700, WindowFullscreen},
		{&WindowState{W: 1000, H: 700, Mode: "minimised"}, 1000, 700, ""},
	}
	for _, c := range cases {
		w, h, mode := ClampWindow(c.in, 900, 600, 640, 480)
		if w != c.w || h != c.h || mode != c.mode {
			t.Errorf("ClampWindow(%+v) = %d %d %q, want %d %d %q", c.in, w, h, mode, c.w, c.h, c.mode)
		}
	}
	path := filepath.Join(t.TempDir(), "session.json")
	s := NewSession()
	s.Window = &WindowState{W: 1300, H: 820, Mode: WindowMaximized}
	if err := SaveSession(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSession(path)
	if err != nil || got.Window == nil || *got.Window != *s.Window {
		t.Fatalf("round trip: %+v %v", got.Window, err)
	}
}
