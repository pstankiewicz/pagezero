package gfx

import "testing"

// Every model caps its undo history, not only the tile/map one (A50-P1).
func TestHistoryCappedForAllModels(t *testing.T) {
	bm := NewBitmap(false)
	w, h := bm.Size()
	vals := make([]int, w*h)
	for i := 0; i < 400; i++ {
		for j := range vals {
			vals[j] = i & 1
		}
		bm.Begin()
		if err := bm.Write(0, 0, w, h, vals); err != nil {
			t.Fatal(err)
		}
		bm.End()
		if bm.HistoryBytes() > HistoryCap+stepBytesMax {
			t.Fatalf("step %d: history holds %d bytes", i, bm.HistoryBytes())
		}
	}
	if bm.HistoryTrimmed() == 0 || bm.UndoSteps() >= 399 {
		t.Errorf("nothing trimmed: %d steps, %d dropped", bm.UndoSteps(), bm.HistoryTrimmed())
	}
	if bm.UndoDepth() != 399 {
		t.Errorf("UndoDepth %d, want 399", bm.UndoDepth())
	}
	for name, c := range map[string]*Core{
		"charset": &NewCharset(false).Core, "text": &NewTextScreen(TextStandard).Core,
		"sprites": &NewSpriteSet(1).Core, "fli": &NewFLI(FLIMulti).Core,
		"nufli": &NewNUFLI(1, 0, 0).Core, "tilemap": &NewTileMapEmpty().Core,
	} {
		if c.histCap != HistoryCap {
			t.Errorf("%s: history cap %d, want %d", name, c.histCap, HistoryCap)
		}
	}
}

// stepBytesMax allows for the step just made, which is always kept.
const stepBytesMax = 8000 * entryBytes
