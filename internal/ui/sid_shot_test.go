package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"

	"pagezero/internal/sid"
)

// TestSIDScreenshots renders the three tabs of the SID panel with synthetic
// tunes to PNG files. It runs only with PZ_SHOTS=<dir>, because it needs a GPU
// context. No real tune and no personal data are involved: the tunes, the names
// and the folder are made by the test.
func TestSIDScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r := newSIDRig(t)
	w, err := headless.NewWindow(r.size.X, r.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	shot := func(name string) {
		r.frame()
		r.frame()
		if err := w.Frame(&r.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.Size()})
		if err := w.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	u := &r.s.sid

	// 1. The player with a playing tune.
	tune := writeTune(t, t.TempDir(), "Synthetic.sid", uiSID("Synthetic Tune", "A. Tester", 3))
	r.s.openPath(tune)
	r.waitSID("frames", func() bool {
		f := u.sess.Scope()
		return u.sess.Snapshot().Frame > 40 && len(f.SIDs) == 1 && len(f.SIDs[0][0]) > 0
	})
	shot("sid-1-player.png")

	// 2. The same, zoomed, with the song 2 chosen, the loop set and a muted voice.
	u.sess.SetMute(0, 2, true)
	r.clickCtl("next")
	time.Sleep(300 * time.Millisecond)
	r.clickCtl("loopA")
	time.Sleep(300 * time.Millisecond)
	r.clickCtl("loopB")
	r.clickCtl("loop")
	u.zoom = true
	r.waitSID("frames", func() bool { return u.sess.Snapshot().Frame > 20 })
	shot("sid-2-player-zoom.png")
	u.zoom = false

	// 3. The HVSC browser with a search.
	*r.hvsc = fakeHVSC(t)
	r.s.sidShow(sidTabHVSC)
	h := &u.hv
	r.waitSID("the index", func() bool { return h.state == hvscReady && h.stil != nil })
	h.search.SetText("hubbard")
	r.frame()
	r.frame()
	h.detailFor = -1
	shot("sid-3-hvsc.png")

	// 4. The HVSC tab with no folder set.
	r.s.sidHide()
	*r.hvsc = ""
	r.s.sidShow(sidTabHVSC)
	shot("sid-4-hvsc-no-path.png")

	// 5. The keyboard with two notes down and a filter.
	r.s.sidShow(sidTabKeys)
	r.frame()
	in := r.s.sidKeyboard().Inst
	in.Wave = 0x20 | 0x40
	in.Filter, in.Mode, in.Cutoff, in.Resonance = true, 0x10, 700, 8
	r.s.sidKeyboard().SetInstrument(in)
	r.router.Queue(key.Event{Name: "Z", State: key.Press})
	r.router.Queue(key.Event{Name: "G", State: key.Press})
	r.frame()
	r.frame()
	r.waitSID("registers", func() bool { return r.s.sidKeyboard().Snapshot().Frame > 10 })
	shot("sid-5-keyboard.png")

	// 6. A tune that is a BASIC program, without ROMs: the message.
	r.s.sidShow(sidTabPlayer)
	bad := writeTune(t, t.TempDir(), "NotATune.sid", []byte("this is not a sid file"))
	r.s.openPath(bad)
	shot("sid-6-error.png")

	// 7. The player in a narrow window (the explorer and the panel share it).
	r.size = image.Pt(900, 700)
	w2, err := headless.NewWindow(r.size.X, r.size.Y)
	if err == nil {
		defer w2.Release()
		r.s.sid.sess.Stop()
		r.s.openPath(tune)
		r.waitSID("frames", func() bool { return u.sess.Snapshot().Frame > 20 })
		r.frame()
		r.frame()
		if err := w2.Frame(&r.ops); err == nil {
			img := image.NewRGBA(image.Rectangle{Max: w2.Size()})
			if err := w2.Screenshot(img); err == nil {
				if f, err := os.Create(filepath.Join(dir, "sid-7-narrow.png")); err == nil {
					_ = png.Encode(f, img)
					f.Close()
				}
			}
		}
	}
	_ = sid.Stopped
}
