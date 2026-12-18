package ui

import (
	"image"
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

func importPageHarness(t *testing.T, size image.Point) (*harness, *importDlg) {
	t.Helper()
	root := writeProject(t, map[string]string{"a.asm": "\trts\n"})
	pic := filepath.Join(root, "stripes.png")
	writeStripes(t, pic)
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.size = size
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	ed, err := gfxed.NewEditor(h.s.tr, gfx.NewBitmap(false))
	if err != nil {
		t.Fatal(err)
	}
	h.s.addGfx(ed)
	h.s.startImport()
	d := h.s.gfx.imp
	h.s.loadImage(pic)
	h.waitFor("conversion", func() bool {
		h.s.pollImport(d)
		return d.res != nil && !d.busy
	})
	for range 4 {
		h.frame()
	}
	return h, d
}

// B28-P4: the picture page has a Tab ring: Tab moves over the buttons, Enter
// presses one, Escape closes the page.
func TestImportPageKeyboard(t *testing.T) {
	for _, size := range []image.Point{{600, 480}, {420, 600}} {
		h, d := importPageHarness(t, size)
		if d.ring.n < 10 {
			t.Fatalf("%v: %d stops in the ring", size, d.ring.n)
		}
		first := d.ring.cur
		h.press(key.NameTab, 0)
		h.frame()
		if d.ring.cur == first {
			t.Fatalf("%v: Tab did not move the ring", size)
		}
		// Walk to the palette buttons and press one with Enter.
		before := d.pal
		for i := 0; i < d.ring.n && d.pal == before; i++ {
			h.press(key.NameTab, 0)
			h.frame()
			h.press(key.NameReturn, 0)
			h.frame()
		}
		if d.pal == before && d.target == 0 && d.dither == 0 && d.fit == 0 && !d.fixedBg {
			t.Fatalf("%v: Enter pressed nothing", size)
		}
		h.press(key.NameEscape, 0)
		if h.s.gfx.imp != nil {
			t.Fatalf("%v: Escape did not close the page", size)
		}
	}
}
