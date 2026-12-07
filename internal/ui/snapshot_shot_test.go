package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"

	"pagezero/internal/snapshot"
)

// TestSnapshotsScreenshot renders the Snapshots tab of the debug dock with
// synthetic snapshots. It runs only with PZ_SHOTS=<dir>, because it needs a GPU
// context.
func TestSnapshotsScreenshot(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r := newDebugRig(t)
	r.size = image.Pt(1280, 800)
	st := r.s.snapStore()
	seedNamed(t, r, st.Root(), [][2]string{
		{"title screen", "before the demo starts"},
		{"level 2 start", "enemies spawn at the left"},
		{"before the crash", "raster bar flickers after this point"},
		{"boss fight", ""},
	})
	r.startDebugging()
	r.s.dbg.tab = tabSnapshots
	r.s.snapDirty = true
	r.s.showSnapshots()
	r.frame()

	w, err := headless.NewWindow(r.size.X, r.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	r.frame()
	r.frame()
	if err := w.Frame(&r.ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: w.Size()})
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "snapshots-tab.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// seedNamed saves snapshots of the given names and notes, one a day.
func seedNamed(t *testing.T, r *debugRig, root string, pairs [][2]string) {
	t.Helper()
	st, err := snapshot.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range pairs {
		tm := time.Now().Add(-time.Duration(len(pairs)-i) * 37 * time.Minute)
		st.SetClock(func() time.Time { return tm })
		pe, err := st.Begin(p[0], p[1], "main")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(pe.Path, make([]byte, 180_000), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Commit(pe); err != nil {
			t.Fatal(err)
		}
	}
}
