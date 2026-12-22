package ui

import (
	"image"
	"testing"

	"pagezero/internal/sid"
)

// TestSIDSegmentedControls clicks every part of the clock, model and pan
// controls and the transport's icons: each drives the setting its text
// button drove, and the panel's controls never overlap, wide or narrow.
func TestSIDSegmentedControls(t *testing.T) {
	r := newSIDRig(t)
	p := writeTune(t, t.TempDir(), "A.sid", uiSID("Alpha", "Someone", 3))
	r.s.openPath(p)
	u := &r.s.sid
	r.waitSID("playing", func() bool { return u.sess.State() == sid.Playing })

	for _, c := range []struct {
		id    string
		check func() bool
	}{
		{"vpal", func() bool { return u.sess.Video == sid.VideoPAL }},
		{"vntsc", func() bool { return u.sess.Video == sid.VideoNTSC }},
		{"vauto", func() bool { return u.sess.Video == sid.VideoAuto }},
		{"m6581", func() bool { return u.sess.Model == sid.Force6581 }},
		{"m8580", func() bool { return u.sess.Model == sid.Force8580 }},
		{"mauto", func() bool { return u.sess.Model == sid.ModelAuto }},
		{"panl", func() bool { return u.sess.PanChoice(0) == sid.PanLeft }},
		{"panc", func() bool { return u.sess.PanChoice(0) == sid.PanCentre }},
		{"panr", func() bool { return u.sess.PanChoice(0) == sid.PanRight }},
		{"pand", func() bool { return u.sess.PanChoice(0) == sid.PanDefault }},
		{"play", func() bool { return u.sess.State() == sid.Paused }},
		{"play", func() bool { return u.sess.State() == sid.Playing }},
	} {
		r.clickCtl(c.id)
		if !c.check() {
			t.Fatalf("%s did not take effect", c.id)
		}
	}
	// The parts of a segmented control are equal and side by side.
	r.frame()
	a, b := u.ctlByID("vauto").r, u.ctlByID("vpal").r
	if a.Dx() != b.Dx() || a.Max.X != b.Min.X || a.Min.Y != b.Min.Y {
		t.Fatalf("segments %v %v", a, b)
	}
	for _, size := range []image.Point{{1280, 800}, {900, 700}} {
		r.size = size
		r.frame()
		r.frame()
		for i, c := range u.ctls {
			for _, d := range u.ctls[i+1:] {
				if c.id == "split" || d.id == "split" {
					continue
				}
				if !c.r.Intersect(d.r).Empty() {
					t.Errorf("%v: %s %v overlaps %s %v", size, c.id, c.r, d.id, d.r)
				}
			}
		}
	}
	r.clickCtl("stop")
	if u.sess.State() != sid.Stopped {
		t.Fatal("stop")
	}
}

// A tune with no Songlengths database (no HVSC folder set) gets a button on
// the playback card that goes to the HVSC tab, where the folder is chosen.
func TestSIDLengthUnknownOffersHVSCFolder(t *testing.T) {
	r := newSIDRig(t)
	u := &r.s.sid
	*r.hvsc = ""
	tune := writeTune(t, t.TempDir(), "Synthetic.sid", uiSID("Synthetic Tune", "A. Tester", 1))
	r.s.openPath(tune)
	r.waitSID("the tune", func() bool { return u.sess != nil && u.sess.Snapshot().Frame > 5 })
	r.frame()
	r.frame()
	found := false
	for _, c := range u.ctls {
		found = found || c.id == "lenhvsc"
	}
	if !found {
		t.Fatal("no button next to the unknown length")
	}
	r.clickCtl("lenhvsc")
	r.frame()
	if u.tab != sidTabHVSC {
		t.Fatalf("tab %v, want the HVSC tab", u.tab)
	}
}
