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

// B28-P4, B29-N1: the picture page has a Tab ring over groups (a row each):
// Tab moves between the groups, the arrows inside one, Enter presses a
// button, and Enter with the ring on no button applies. Escape closes.
func TestImportPageKeyboard(t *testing.T) {
	for _, size := range []image.Point{{600, 480}, {420, 600}} {
		h, d := importPageHarness(t, size)
		if d.ring.n < 10 || d.ring.cur != -1 {
			t.Fatalf("%v: %d stops, ring on %d", size, d.ring.n, d.ring.cur)
		}
		// Tab goes over the groups only: a handful of presses to the end.
		tabs := 0
		seen := map[int]bool{}
		for d.ring.cur < 0 || !seen[d.ring.gof[d.ring.cur]] {
			if d.ring.cur >= 0 {
				seen[d.ring.gof[d.ring.cur]] = true
			}
			h.press(key.NameTab, 0)
			tabs++
			if tabs > 12 {
				t.Fatalf("%v: more than 12 Tab presses to cycle (%d stops)", size, d.ring.n)
			}
		}
		if len(seen) < 5 {
			t.Fatalf("%v: only %d groups", size, len(seen))
		}
		// Palette group: Tab to it, Right moves inside it, Enter presses.
		d.ring.cur = -1
		h.press(key.NameTab, 0) // target
		h.press(key.NameTab, 0) // palette
		first := d.ring.cur
		h.press(key.NameRightArrow, 0)
		if d.ring.cur != first+1 {
			t.Fatalf("%v: Right moved the ring %d to %d", size, first, d.ring.cur)
		}
		h.press(key.NameReturn, 0)
		if d.pal != 1 {
			t.Fatalf("%v: Enter on a button did not press it (pal %d)", size, d.pal)
		}
		if h.s.gfx.imp == nil {
			t.Fatalf("%v: Enter on a button applied the import", size)
		}
		h.press(key.NameEscape, 0)
		if h.s.gfx.imp != nil {
			t.Fatalf("%v: Escape did not close the page", size)
		}
	}
}

// B29-N1: Enter with the ring on no button applies the import.
func TestImportPageEnterApplies(t *testing.T) {
	h, d := importPageHarness(t, image.Pt(600, 480))
	if d.ring.cur != -1 {
		t.Fatalf("ring on %d at open", d.ring.cur)
	}
	h.press(key.NameReturn, 0)
	if h.s.gfx.imp != nil {
		t.Fatal("Enter did not apply the import")
	}
}

// B29-N2: the picture list of the import window is a stop with arrow keys.
func TestImportListKeyboard(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "\trts\n"})
	writeStripes(t, filepath.Join(root, "a.png"))
	writeStripes(t, filepath.Join(root, "b.png"))
	writeStripes(t, filepath.Join(root, "c.png"))
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.size = image.Pt(600, 480)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	ed, err := gfxed.NewEditor(h.s.tr, gfx.NewBitmap(false))
	if err != nil {
		t.Fatal(err)
	}
	h.s.addGfx(ed)
	h.s.startImport()
	d := h.s.gfx.imp
	h.waitFor("scan", func() bool { return len(d.files) == 3 })
	// The path field has the keyboard; Down hands it to the list.
	if !h.router.Source().Focused(&h.s.gfx.ask.ed) {
		t.Fatal("the path field has no focus")
	}
	h.press(key.NameDownArrow, 0)
	if !h.router.Source().Focused(&d.listTag) {
		t.Fatal("the list cannot take the keyboard")
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	if d.listSel != 2 {
		t.Fatalf("Down twice: %d", d.listSel)
	}
	h.press(key.NameUpArrow, 0)
	if d.listSel != 1 {
		t.Fatalf("Up: %d", d.listSel)
	}
	h.press(key.NameHome, 0)
	h.press(key.NameEnd, 0)
	if d.listSel != 2 {
		t.Fatalf("End: %d", d.listSel)
	}
	h.press(key.NameUpArrow, 0)
	want := d.files[1]
	h.press(key.NameReturn, 0)
	h.waitFor("picture", func() bool { return d.img != nil })
	if filepath.Base(d.path) != filepath.Base(want) {
		t.Fatalf("Enter opened %q, want %q", d.path, want)
	}
}
