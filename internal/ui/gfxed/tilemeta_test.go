package gfxed

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"pagezero/internal/gfx"
)

func TestTileMetaMapToolsAndZoom(t *testing.T) {
	h := newTileHarness(t)
	m := h.ed.Model().(*gfx.TileMap)
	h.ed.SelectTile(1)
	h.ed.SetTileName("wall")
	h.ed.SetTileTag(7)
	h.ed.SetCharMaterial(5)
	if m.TileName(1) != "wall" || m.TileTag(1) != 7 || m.CharAttr(0)>>4 != 5 {
		t.Fatalf("meta %q %d %x", m.TileName(1), m.TileTag(1), m.CharAttr(0))
	}
	h.ed.Undo()
	if m.CharAttr(0)>>4 == 5 {
		t.Fatal("material not undone")
	}

	// Rectangle fill is one step.
	d := m.UndoDepth()
	h.ed.FillMapRect(image.Rect(1, 1, 4, 3))
	if m.UndoDepth() != d+1 || m.MapCell(3, 2) != 1 || m.MapCell(4, 2) != 0 || m.MapCell(0, 0) != 0 {
		t.Fatalf("rect: depth %d->%d", d, m.UndoDepth())
	}
	// Flood replaces the connected cells of equal value.
	h.ed.FloodMap(0, 0)
	if m.MapCell(0, 0) != 1 || m.MapCell(7, 5) != 1 {
		t.Fatal("flood did not reach the outside")
	}
	// Copy and paste of a selection.
	h.ed.SelectMapCells(image.Rect(1, 1, 3, 2))
	h.ed.CopyMap()
	h.ed.SelectTile(0)
	h.ed.FillMapRect(image.Rect(0, 0, 8, 6))
	h.ed.SelectMapCells(image.Rect(5, 4, 6, 5))
	d = m.UndoDepth()
	h.ed.PasteMap()
	if m.UndoDepth() != d+1 || m.MapCell(5, 4) != 1 || m.MapCell(6, 4) != 1 || m.MapCell(4, 4) != 0 {
		t.Fatal("paste")
	}
	// A paste at the edge drops what falls outside.
	h.ed.SelectMapCells(image.Rect(7, 5, 8, 6))
	h.ed.PasteMap()
	if m.MapCell(7, 5) != 1 {
		t.Fatal("edge paste")
	}
	// Zoom limits.
	h.ed.SetMapZoom(99)
	h.ed.SetSheetZoom(0)
	h.settle()
	if s, _, mz := h.ed.TileZooms(); s != 1 || mz != 8 {
		t.Fatalf("zooms %d %d", s, mz)
	}
}

func TestConvertFLIFamily(t *testing.T) {
	h := newFLIHarness(t, gfx.AFLI)
	h.ed.SetInk(5)
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(20, 10), h.ed.PixelAt(26, 10))
	if tg, ok := h.ed.Target(); !ok || tg != TargetAFLI {
		t.Fatal("target")
	}
	for _, tg := range []FLITarget{TargetFLI, TargetIFLI, TargetNUFLI} {
		start := time.Now()
		ed, bad, err := h.ed.ConvertTo(tg)
		if err != nil {
			t.Fatal(tg, err)
		}
		if got, _ := ed.Target(); got != tg {
			t.Fatalf("target %v, want %v", got, tg)
		}
		if len(ed.Marks()) != len(bad) {
			t.Fatal("marks")
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("conversion to %v took %v", tg, d)
		}
	}
	// Two colours always fit NUFLI: nothing is lost.
	two := make([]uint8, picW*picH)
	for i := range two {
		two[i] = 15
	}
	for x := 20; x < 40; x++ {
		two[10*picW+x] = 5
	}
	nu, bad, err := NewFromColours(tr(t), TargetNUFLI, two)
	if err != nil || len(bad) != 0 || nu.nf.At(30, 10) != 5 || nu.nf.At(30, 11) != 15 {
		t.Fatalf("two colours: %v, %d conflicts", err, len(bad))
	}
	if _, _, err := h.ed.ConvertTo(TargetAFLI); err == nil {
		t.Fatal("converted to the same mode")
	}
	// A cell row with more colours than the mode holds is reported and marked.
	img := make([]uint8, picW*picH)
	for i := 0; i < 8; i++ {
		img[100*picW+40+i] = uint8(i)
	}
	ed, bad, err := NewFromColours(tr(t), TargetAFLI, img)
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) == 0 || len(ed.Marks()) != len(bad) {
		t.Fatalf("conflicts %d, marks %d", len(bad), len(ed.Marks()))
	}
	// The first edit clears the marks.
	ed.SetInk(3)
	ed.commit()
	if len(ed.Marks()) != 0 {
		t.Fatal("marks survive an edit")
	}
}

func TestPRGNoteForROMFont(t *testing.T) {
	ed, err := NewEditor(tr(t), gfx.NewTextScreen(gfx.TextStandard))
	if err != nil {
		t.Fatal(err)
	}
	if ed.PRGNote() != "" {
		t.Fatal("note without fonts")
	}
	ed.SetFonts([]Font{{Name: "ROM", Data: make([]byte, gfx.CharsetBytes), ROM: true}})
	if ed.PRGNote() == "" {
		t.Fatal("no note for a ROM font")
	}
	ed.SetFonts([]Font{{Name: "mine", Data: make([]byte, gfx.CharsetBytes)}})
	if ed.PRGNote() != "" {
		t.Fatal("note for own font")
	}
}
