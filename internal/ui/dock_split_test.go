package ui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/ide"
)

// barY is the y of the middle of the dock's splitter in the window.
func (r *debugRig) barY() int {
	return r.s.mainOrg.Y + r.size.Y - r.s.mainOrg.Y - 24 - r.s.dbg.dockHeight() - 2
}

func (r *debugRig) mouse(k pointer.Kind, x, y int) {
	r.router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(x), float32(y))})
	r.frame()
	r.frame()
}

func TestDockSplitterDragKeyboardAndReset(t *testing.T) {
	r := newDockRig(t, image.Pt(1400, 900))
	s, d := r.s, r.s.dbg
	h0, rows0 := d.dockHeight(), d.rows()
	if s.dockHeightDp != 0 || rows0 != dockRowsDefault {
		t.Fatalf("default: %d dp, %d rows", s.dockHeightDp, rows0)
	}
	x, y := s.mainOrg.X+300, r.barY()
	r.mouse(pointer.Move, x, y)
	r.mouse(pointer.Press, x, y)
	r.mouse(pointer.Move, x, y-60)
	r.mouse(pointer.Move, x, y-60) // the bar has moved: the pointer is on it again
	r.mouse(pointer.Release, x, y-60)
	if got := d.dockHeight(); got < h0+40 || got > h0+80 {
		t.Fatalf("dock %d px after a drag of 60 px, was %d", got, h0)
	}
	if d.rows() <= rows0 || s.dockHeightDp == 0 {
		t.Errorf("rows %d (was %d), %d dp", d.rows(), rows0, s.dockHeightDp)
	}

	// It is remembered in the session.
	s.sess = ide.NewSession()
	s.cfg = &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	s.saveSession()
	if saved, err := ide.LoadSession(s.cfg.SessionPath()); err != nil || saved.DockHeight != s.dockHeightDp {
		t.Fatalf("session %+v %v", saved, err)
	}

	// The keyboard: Up grows by a row, Down shrinks.
	r.router.Queue(key.FocusEvent{Focus: true})
	d.barFocus = true
	h1 := d.dockHeight()
	r.router.Source().Execute(key.FocusCmd{Tag: &d.bar.tag})
	r.frame()
	r.press(key.NameUpArrow, 0)
	if got := d.dockHeight() - h1; got < d.rowH-2 || got > d.rowH+2 {
		t.Errorf("Up changed the height by %d, a row is %d", got, d.rowH)
	}

	// The limits.
	s.dockHeightDp = 100000
	r.frame()
	if got := d.dockHeight(); got > (r.size.Y-r.s.mainOrg.Y)*3/5+1 {
		t.Errorf("dock %d px in a window of %d", got, r.size.Y)
	}
	s.dockHeightDp = 1
	r.frame()
	if d.rows() < minDockRows {
		t.Errorf("%d rows", d.rows())
	}

	// A double click gives the default back.
	s.dockHeightDp = 300
	r.frame()
	r.frame()
	y = r.barY()
	r.mouse(pointer.Press, x, y)
	r.mouse(pointer.Release, x, y)
	r.mouse(pointer.Press, x, y)
	r.mouse(pointer.Release, x, y)
	if s.dockHeightDp != 0 || d.dockHeight() != h0 {
		t.Errorf("after a double click: %d dp, %d px (default %d)", s.dockHeightDp, d.dockHeight(), h0)
	}
}

// A drag of the splitter ends in a quiet window: no frames are asked for.
func TestDockSplitterNoIdleFramesAfterDrag(t *testing.T) {
	r := newDockRig(t, image.Pt(1400, 900))
	s := r.s
	settle := func() {
		time.Sleep(10 * time.Millisecond)
		for i := 0; i < 3; i++ {
			r.frame()
		}
	}
	settle()
	_, base := r.router.WakeupTime() // what the dock asks for with no drag at all
	x, y := s.mainOrg.X+300, r.barY()
	r.mouse(pointer.Move, x, y)
	r.mouse(pointer.Press, x, y)
	r.mouse(pointer.Move, x, y-40)
	r.mouse(pointer.Release, x, y-40)
	settle()
	if s.dockHeightDp == 0 {
		t.Fatal("the drag did nothing")
	}
	// (The session rig may ask for frames of its own; the drag adds none.)
	if _, ok := r.router.WakeupTime(); ok && !base {
		t.Fatal("a frame is due after the drag")
	}
}

// The registers column collapses to a strip and comes back; the choice is
// in the session.
func TestDockRegistersColumnCollapses(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s, d := r.s, r.s.dbg
	if !d.regsShown {
		t.Fatal("no registers column at 1600 px")
	}
	s.toggleRegsColumn()
	r.frame()
	r.frame()
	if d.regsShown || !s.regsHidden() {
		t.Fatal("the column did not collapse")
	}
	// The strip brings it back.
	var strip *zone
	for i, z := range d.zones {
		if z.r.Min.X == 0 && z.r.Dx() < 40 && z.r.Min.Y > d.groupH+d.panelH-1 {
			strip = &d.zones[i]
		}
	}
	if strip == nil {
		t.Fatal("no strip to bring the column back")
	}
	s.cfg = &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	s.sess = ide.NewSession()
	s.saveSession()
	if saved, err := ide.LoadSession(s.cfg.SessionPath()); err != nil || !saved.DockRegsTabs[panelDefs[d.tab].id] {
		t.Fatalf("session %+v %v", saved, err)
	}
	strip.act()
	r.frame()
	r.frame()
	if !d.regsShown || s.regsHidden() {
		t.Fatal("the column did not come back")
	}
	// A panel with no room for the column shows no strip either.
	s.toggleRegsColumn()
	s.selectTab(tabProfile)
	r.frame()
	r.frame()
	for _, z := range d.zones {
		if z.r.Min.X == 0 && z.r.Dx() < 40 && z.r.Min.Y > d.groupH+d.panelH-1 {
			t.Error("a strip for the column on a wide panel")
		}
	}
}

// Several drag events in one frame each give the height from the press and
// the pointer, not from the height an earlier event of the frame set: the
// dock follows the pointer and does not run ahead of it.
func TestDockSplitterManyDragEventsInOneFrame(t *testing.T) {
	r := newDockRig(t, image.Pt(1400, 900))
	s, d := r.s, r.s.dbg
	h0 := d.dockHeight()
	x, y := s.mainOrg.X+300, r.barY()
	r.mouse(pointer.Move, x, y)
	r.mouse(pointer.Press, x, y)
	q := func(py int) {
		r.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(x), float32(py))})
	}
	q(y - 10)
	q(y - 25)
	q(y - 40)
	r.frame()
	r.frame()
	r.mouse(pointer.Release, x, y-40)
	got := d.dockHeight() - h0
	if got < 36 || got > 44 {
		t.Fatalf("dock grew by %d px after a drag of 40 px (three events in one frame)", got)
	}
}

// Collapsing the registers column on one panel leaves the others alone.
func TestDockRegistersCollapseIsPerPanel(t *testing.T) {
	r := newDockRig(t, image.Pt(1600, 900))
	s := r.s
	s.selectTab(tabStack)
	r.frame()
	s.toggleRegsColumn()
	if !s.regsHidden() {
		t.Fatal("not collapsed on the stack")
	}
	s.selectTab(tabDisasm)
	r.frame()
	if s.regsHidden() {
		t.Fatal("the choice of the stack leaked to the disassembly")
	}
	s.selectTab(tabStack)
	if !s.regsHidden() {
		t.Fatal("the stack forgot its choice")
	}
}

// U58-R3: Escape during a drag of the dock's bar puts the height back.
func TestDockSplitterEscapeRestores(t *testing.T) {
	r := newDockRig(t, image.Pt(1400, 900))
	s, d := r.s, r.s.dbg
	h0 := d.dockHeight()
	x, y := s.mainOrg.X+300, r.barY()
	r.mouse(pointer.Move, x, y)
	r.mouse(pointer.Press, x, y)
	r.mouse(pointer.Move, x, y-60)
	r.mouse(pointer.Move, x, y-60)
	if d.dockHeight() <= h0 {
		t.Fatalf("the drag did not grow the dock: %d", d.dockHeight())
	}
	r.press(key.NameEscape, 0)
	if d.dockHeight() != h0 || s.dockHeightDp != 0 {
		t.Fatalf("Escape: dock %d px (%d dp), want %d px", d.dockHeight(), s.dockHeightDp, h0)
	}
	r.mouse(pointer.Release, x, y)
	if d.dockHeight() != h0 {
		t.Fatalf("the release after Escape changed the dock: %d", d.dockHeight())
	}
}
