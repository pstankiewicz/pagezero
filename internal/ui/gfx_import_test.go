package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

// writeStripes writes a synthetic picture of coloured stripes.
func writeStripes(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	cols := []color.NRGBA{{0, 0, 0, 255}, {255, 255, 255, 255}, {136, 0, 0, 255}, {0, 136, 255, 255}}
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			img.SetNRGBA(x, y, cols[(x/20+y/25)%len(cols)])
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportAppliesAsOneUndoStep(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "\trts\n"})
	pic := filepath.Join(root, "stripes.png")
	writeStripes(t, pic)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })

	bm := gfx.NewBitmap(false)
	ed, err := gfxed.NewEditor(h.s.tr, bm)
	if err != nil {
		t.Fatal(err)
	}
	h.s.addGfx(ed)
	blank := append([]byte(nil), ed.Bytes(gfx.PartData)...)

	h.s.startImport()
	d := h.s.gfx.imp
	if d == nil {
		t.Fatal("no import dialog")
	}
	if d.target != 0 {
		t.Fatalf("target %d, want the hires bitmap of the open editor", d.target)
	}
	h.s.loadImage(pic)
	h.waitFor("conversion", func() bool {
		h.s.pollImport(d)
		return d.res != nil && !d.busy
	})
	if d.res.err != nil {
		t.Fatal(d.res.err)
	}
	if d.res.errv < 0 || d.res.preview == nil {
		t.Fatalf("no error number or preview: %+v", d.res)
	}

	depth := ed.Modified()
	h.s.applyImport()
	if h.s.gfx.imp != nil {
		t.Fatal("dialog still open")
	}
	if !ed.Modified() || depth {
		t.Fatal("the editor was not changed by the import")
	}
	got := append([]byte(nil), ed.Bytes(gfx.PartData)...)
	if bytes.Equal(got, blank) {
		t.Fatal("bitmap unchanged")
	}
	if !ed.Undo() {
		t.Fatal("no undo step")
	}
	if !bytes.Equal(ed.Bytes(gfx.PartData), blank) {
		t.Fatal("one undo did not revert the whole import")
	}
	if ed.Undo() {
		t.Fatal("the import took more than one undo step")
	}
}

func TestImportTextNeedsCharROM(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "\trts\n"})
	pic := filepath.Join(root, "stripes.png")
	writeStripes(t, pic)
	deps, _ := fakeDeps(t, false) // no emulator: no character ROM
	h := newHarness(t, filepath.Join(root, "a.asm"), deps)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.startImport()
	d := h.s.gfx.imp
	d.target = 4
	h.s.loadImage(pic)
	h.waitFor("picture", func() bool {
		h.s.pollImport(d)
		return d.img != nil
	})
	h.s.runImport()
	if d.note == "" || d.busy || d.res != nil {
		t.Fatalf("text import must be disabled with a message; note %q busy %v", d.note, d.busy)
	}
}
