package ide

import (
	"image"
	"path/filepath"
	"reflect"
	"testing"
)

// Owner, 2026-12-24: the window comes back where it was closed, unless the
// screen it was on is gone or changed; the title bar is never off-screen.
func TestPlaceWindow(t *testing.T) {
	r := image.Rect
	// A laptop panel (macOS points) with a bigger monitor above it, whose
	// coordinates are negative, and one on the left.
	laptop := r(0, 25, 1512, 949)
	above := r(-200, -1415, 2360, -25)
	left := r(-1920, 0, 0, 1050)
	// Windows, mixed DPI, physical pixels: a 100 % primary and a 150 % 4K
	// monitor to its right, higher up; the taskbar takes 40 px of each.
	primary := r(0, 0, 1920, 1040)
	fourK := r(1920, -400, 5760, 1720)
	// X11 without Xinerama: one work area for all monitors.
	x11 := r(0, 27, 3840, 1080)

	at := func(x, y, w, h int) *WindowState {
		return &WindowState{W: 1000, H: 700, Frame: &ScreenRect{X: x, Y: y, W: w, H: h}}
	}
	cases := []struct {
		name  string
		w     *WindowState
		areas []image.Rectangle
		want  image.Point
		ok    bool
	}{
		{"nothing saved", nil, []image.Rectangle{laptop}, image.Point{}, false},
		{"size only (Wayland)", &WindowState{W: 1000, H: 700}, []image.Rectangle{laptop}, image.Point{}, false},
		{"no screens known", at(100, 100, 800, 600), nil, image.Point{}, false},
		{"same place", at(100, 100, 800, 600), []image.Rectangle{laptop}, image.Pt(100, 100), true},
		{"monitor above, negative y", at(300, -1200, 1600, 1000), []image.Rectangle{laptop, above, left}, image.Pt(300, -1200), true},
		{"monitor on the left, negative x", at(-1800, 40, 1200, 800), []image.Rectangle{laptop, above, left}, image.Pt(-1800, 40), true},
		{"monitor above unplugged", at(300, -1200, 1600, 1000), []image.Rectangle{laptop}, image.Point{}, false},
		{"title bar under the menu bar", at(100, 10, 800, 600), []image.Rectangle{laptop}, image.Pt(100, 25), true},
		{"partly off the right edge", at(1000, 100, 800, 600), []image.Rectangle{laptop}, image.Pt(712, 100), true},
		{"mostly off the right edge", at(1200, 100, 800, 600), []image.Rectangle{laptop}, image.Point{}, false},
		{"taller than the screen keeps the top", at(10, -50, 800, 1100), []image.Rectangle{laptop}, image.Pt(10, 25), true},
		{"4K monitor, mixed DPI", at(2500, -200, 1800, 1250), []image.Rectangle{primary, fourK}, image.Pt(2500, -200), true},
		{"4K monitor now 1080p", at(3500, 900, 1800, 1250), []image.Rectangle{primary, r(1920, -400, 3840, 640)}, image.Point{}, false},
		{"straddling, more on the primary", at(1200, 100, 1000, 700), []image.Rectangle{primary, fourK}, image.Pt(920, 100), true},
		{"X11 one area", at(2000, 0, 1200, 800), []image.Rectangle{x11}, image.Pt(2000, 27), true},
		{"damaged frame", &WindowState{W: 1000, H: 700, Frame: &ScreenRect{X: 1 << 30, Y: 0, W: 10, H: 10}}, []image.Rectangle{laptop}, image.Point{}, false},
		{"empty frame", at(10, 10, 0, 600), []image.Rectangle{laptop}, image.Point{}, false},
	}
	for _, c := range cases {
		got, ok := PlaceWindow(c.w, c.areas)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: PlaceWindow = %v %v, want %v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

// Two monitors with the same overlap: the one the window was on wins.
func TestPlaceWindowPrefersSavedWorkArea(t *testing.T) {
	a, b := image.Rect(0, 0, 1000, 800), image.Rect(1000, 0, 2000, 800)
	w := &WindowState{Frame: &ScreenRect{X: 800, Y: 0, W: 400, H: 300}, WorkArea: NewScreenRect(b)}
	if p, ok := PlaceWindow(w, []image.Rectangle{a, b}); !ok || p != image.Pt(1000, 0) {
		t.Fatalf("got %v %v", p, ok)
	}
	w.WorkArea = NewScreenRect(a)
	if p, ok := PlaceWindow(w, []image.Rectangle{a, b}); !ok || p != image.Pt(600, 0) {
		t.Fatalf("got %v %v", p, ok)
	}
}

func TestScreenRectStore(t *testing.T) {
	if NewScreenRect(image.Rectangle{}) != nil || NewScreenRect(image.Rect(0, 0, 1<<21, 10)) != nil {
		t.Fatal("an empty or huge rectangle is kept")
	}
	path := filepath.Join(t.TempDir(), "session.json")
	s := NewSession()
	s.Window = &WindowState{W: 1300, H: 820, Mode: WindowMaximized,
		Frame: NewScreenRect(image.Rect(-1900, -300, -600, 560)), WorkArea: NewScreenRect(image.Rect(-1920, -400, 0, 680))}
	if err := SaveSession(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSession(path)
	if err != nil || !reflect.DeepEqual(got.Window, s.Window) {
		t.Fatalf("round trip: %+v %v", got.Window, err)
	}
	if got.Window.Frame.Rect() != image.Rect(-1900, -300, -600, 560) {
		t.Fatalf("frame %v", got.Window.Frame.Rect())
	}
}
