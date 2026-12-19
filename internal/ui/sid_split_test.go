package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/ide"
)

func (r *sidRig) panelTop() int { return r.size.Y - 24 - r.s.sid.size.Y }

func TestSIDPanelSplitterByMouseAndKeyboardIsRemembered(t *testing.T) {
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	r := newSIDRigCfg(t, cfg)
	r.s.sidShow(sidTabPlayer)
	r.frame()
	r.frame()
	u := &r.s.sid
	h0 := u.size.Y
	if u.heightDp != 0 || u.ctlByID("split") == nil {
		t.Fatalf("height %d, split control %v", u.heightDp, u.ctlByID("split"))
	}

	// Drag the bar up by 120 px with the mouse.
	x, y := r.s.mainOrg.X+200, r.panelTop()+2
	send := func(k pointer.Kind, yy int) {
		r.router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(x), float32(yy))})
		r.frame()
		r.frame()
	}
	send(pointer.Move, y)
	send(pointer.Press, y)
	send(pointer.Move, y-60)
	send(pointer.Move, r.panelTop()+2-60) // the bar has moved: still 60 px more
	send(pointer.Release, r.panelTop()+2)
	if got := u.size.Y; got < h0+100 || got > h0+140 {
		t.Fatalf("the panel is %d px high after a drag of 120 px, was %d", got, h0)
	}
	if u.heightDp == 0 {
		t.Fatal("the height is not remembered by the panel")
	}

	// The keyboard: focus the bar, Up grows by a row, Down shrinks, Shift by four.
	u.focusID = "split"
	h1 := u.size.Y
	r.press(key.NameUpArrow, 0)
	if got := u.size.Y - h1; got < u.rowH-2 || got > u.rowH+2 {
		t.Errorf("Up changed the height by %d, a row is %d", got, u.rowH)
	}
	r.press(key.NameDownArrow, key.ModShift)
	if got := h1 + u.rowH - u.size.Y; got < 4*u.rowH-8 || got > 4*u.rowH+8 {
		t.Errorf("Shift+Down changed the height by %d", got)
	}

	// The limits: never above 80 % of the column, never under six rows.
	u.heightDp = 100000
	r.frame()
	if u.size.Y > (r.size.Y-48)*4/5+1 {
		t.Errorf("the panel is %d px high in a window of %d", u.size.Y, r.size.Y)
	}
	u.heightDp = 1
	r.frame()
	if u.size.Y < u.rowH*6 {
		t.Errorf("the panel is %d px high", u.size.Y)
	}
	u.heightDp = 300
	r.frame()
	r.frame()
	want := u.size.Y

	// It is in the session file and comes back in the next run.
	r.s.saveSession()
	sess, err := ide.LoadSession(cfg.SessionPath())
	if err != nil || sess.SIDPanelHeight != 300 {
		t.Fatalf("session: %+v %v", sess, err)
	}
	r2 := newSIDRigCfg(t, cfg)
	if r2.s.sid.heightDp != 300 {
		t.Fatalf("restored height %d", r2.s.sid.heightDp)
	}
	r2.s.sidShow(sidTabPlayer)
	r2.frame()
	r2.frame()
	if r2.s.sid.size.Y != want {
		t.Errorf("restored panel is %d px high, was %d", r2.s.sid.size.Y, want)
	}
}

func TestSIDSessionClampsThePanelHeight(t *testing.T) {
	dir := t.TempDir()
	cfg := &ide.UserConfig{Dir: dir}
	s := ide.NewSession()
	s.SIDPanelHeight = 99999
	if err := ide.SaveSession(cfg.SessionPath(), s); err != nil {
		t.Fatal(err)
	}
	got, err := ide.LoadSession(cfg.SessionPath())
	if err != nil || got.SIDPanelHeight != ide.MaxSIDPanelHeight {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSIDHVSCClickSelectsTheRowAndDoubleClickPlays(t *testing.T) {
	r := newSIDRig(t)
	*r.hvsc = fakeHVSC(t)
	r.s.sidShow(sidTabHVSC)
	u := &r.s.sid
	h := &u.hv
	r.waitSID("the index", func() bool { return h.state == hvscReady })
	r.frame()
	r.frame()
	c := u.ctlByID("row2")
	if c == nil {
		t.Fatal("no row2 control")
	}
	click := func() {
		x := float32(r.s.mainOrg.X + c.r.Min.X + 20)
		y := float32(r.panelTop() + c.r.Min.Y + c.r.Dy()/2)
		for _, k := range []pointer.Kind{pointer.Move, pointer.Press, pointer.Release} {
			r.router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)})
			r.frame()
		}
	}
	click()
	if h.sel != 2 {
		t.Fatalf("one click selected row %d, want 2", h.sel)
	}
	if u.sess != nil {
		t.Fatal("one click played a tune")
	}
	click()
	r.waitSID("playing", func() bool { return u.sess != nil })
	if u.focusID != "list" {
		t.Errorf("focus %q after a click on a row", u.focusID)
	}
}
