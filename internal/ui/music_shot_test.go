package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"

	"pagezero/internal/project"
)

// shot renders the harness window to a PNG in dir.
func (h *harness) shot(t *testing.T, dir, name string) {
	t.Helper()
	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	h.frame()
	if err := w.Frame(&h.ops); err != nil {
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

// TestMusicScreenshots renders the music panel, the effects editor and the SID
// tab with synthetic data. It runs only with PZ_SHOTS=<dir>.
func TestMusicScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	toml := "sid_chips = [0xD420]\n" + musicToml + "\n[[music]]\nname = \"title\"\nfile = \"music/title.sid\"\nsong = \"music/title.sng\"\ntracker = \"goattracker\"\n" +
		"\n[[music]]\nname = \"ingame\"\nfile = \"music/ingame.sid\"\n"
	h := musicRig(t, map[string]string{
		"pagezero.toml":     toml,
		"music/title.sid":   string(tunePSID(0x1000, 0x500)),
		"music/title.sng":   "song",
		"music/ingame.sid":  string(tunePSID(0x2000, 0x400)),
		"music/effects.sfx": "",
	})
	h.size = image.Pt(1280, 720)
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	h.shot(t, dir, "music-tunes.png")

	// The effects editor with two effects.
	_ = os.Remove(filepath.Join(h.s.ws.Project.Root, "music", "effects.sfx"))
	h.s.mus.sfx.loaded = false
	h.s.toggleMusic(musicTabSFX)
	h.frame()
	f := &h.s.mus.sfx
	e := &f.bank.Effects[0]
	e.Name, e.Note, e.Length, e.Gate = "laser", 69, 24, 8
	e.Arp, e.ArpSpeed = []int{0, 4, 7}, 2
	e.Pulse.Speed = 180
	e.Filter.On = true
	e.Slide = -20
	e.Wave = append(e.Wave, struct {
		Frame int
		Bits  byte
	}{12, 0x80})
	h.s.sfxChanged()
	h.s.sfxSelect(0)
	h.press(key.NameDownArrow, 0)
	h.shot(t, dir, "music-sfx.png")

	// The SID tab with registers at a stop.
	r := newDebugRig(t)
	r.size = image.Pt(1280, 720)
	root := r.s.ws.Project.Root
	_ = os.MkdirAll(filepath.Join(root, "music"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "music", "title.sid"), tunePSID(0x1000, 0x500), 0o644)
	r.s.ws.Project.Music = []project.Music{{Name: "title", File: "music/title.sid"}}
	copy(r.fake.Mem[0xD400:], []byte{0x45, 0x1D, 0x00, 0x08, 0x41, 0x09, 0xF0, 0x00, 0x11, 0x80, 0x04, 0x21, 0x0A, 0xA2, 0x3A, 0x1C, 0x00, 0x20, 0x41, 0x05, 0x69, 0x00, 0x03, 0x40, 0x00})
	r.fake.Mem[0xD415], r.fake.Mem[0xD416], r.fake.Mem[0xD417], r.fake.Mem[0xD418] = 0x03, 0x58, 0xA3, 0x1F
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabSID)
	r.waitFor("the SID registers", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.SID) == 1 })
	r.frame()
	r.shot(t, dir, "debug-sid.png")
}
