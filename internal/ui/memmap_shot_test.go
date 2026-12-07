package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"

	"pagezero/internal/machine"
	"pagezero/internal/memmap"
)

// TestMemmapScreenshot renders the panel with synthetic segments. It runs
// only with PZ_SHOTS=<dir>, because it needs a GPU context.
func TestMemmapScreenshot(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	h := mmRig(t, mmSrc)
	h.size = image.Pt(1280, 800)
	mm := &h.s.mm
	mm.port, mm.hasPort = 0x35, true
	mm.m = memmap.Build(memmap.Input{
		Machine: machine.C64, LoadAddress: 0x0801, Size: 0x1000, Port: 0x35, HasPort: true,
		HasD018: true, D018: 0x14,
		Media: []memmap.Segment{
			{Name: "tune.sid", Kind: memmap.KindMusic, Start: 0x1700, End: 0x1C00},
			{Name: "sprites", Kind: memmap.KindGraphics, Start: 0x2000, End: 0x2400},
			{Name: "bitmap", Kind: memmap.KindGraphics, Start: 0x4000, End: 0x5F40},
			{Name: "font", Kind: memmap.KindCharset, Start: 0x6000, End: 0x6800},
			{Name: "irq", Kind: memmap.KindCode, Start: 0xC000, End: 0xC300},
			{Name: "tables", Kind: memmap.KindData, Start: 0xC400, End: 0xC900},
		},
	})
	mm.visible = true
	h.frame()
	h.frame()
	mm.hover, mm.hoverOn, mm.hoverAt = 3, true, image.Pt(300, 40)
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
	f, err := os.Create(filepath.Join(dir, "memmap.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
