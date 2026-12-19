package gfxed

import (
	"testing"

	"pagezero/internal/gfx"
)

// A save point is a state, not a depth: Save, Undo past it and a new edit must
// leave the tab modified (audit 29 A, BUG 2).
func TestSavePointSurvivesUndoThenNewEdit(t *testing.T) {
	tm, err := gfx.NewTileMap(gfx.TileMulti, 2, 2, 8, 6)
	if err != nil {
		t.Fatal(err)
	}
	kinds := []struct {
		name  string
		model any
		edit  func(i int)
	}{}
	cs := gfx.NewCharset(false)
	kinds = append(kinds, struct {
		name  string
		model any
		edit  func(i int)
	}{"charset", cs, func(i int) { _ = cs.SetGlyph(65, [8]byte{byte(i + 1)}) }})
	bm := gfx.NewBitmap(false)
	kinds = append(kinds, struct {
		name  string
		model any
		edit  func(i int)
	}{"bitmap", bm, func(i int) { _ = bm.Set(i, 0, 1) }})
	ss := gfx.NewSpriteSet(2)
	kinds = append(kinds, struct {
		name  string
		model any
		edit  func(i int)
	}{"sprites", ss, func(i int) { _ = ss.Sprite(0).Set(i, 0, 1) }})
	ts := gfx.NewTextScreen(gfx.TextStandard)
	kinds = append(kinds, struct {
		name  string
		model any
		edit  func(i int)
	}{"screen", ts, func(i int) { _ = ts.SetCell(i, 0, gfx.Cell{Code: byte(i + 1)}) }})
	if _, err := tm.AddTile(); err != nil {
		t.Fatal(err)
	}
	tm.ClearHistory()
	kinds = append(kinds, struct {
		name  string
		model any
		edit  func(i int)
	}{"map", tm, func(i int) { _ = tm.SetMapCell(i, 0, 1) }})
	fl := gfx.NewFLI(gfx.IFLI)
	kinds = append(kinds, struct {
		name  string
		model any
		edit  func(i int)
	}{"fli", fl, func(i int) { _ = fl.Set(30+i, 0, 1) }})

	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			h := newHarness(t, k.model)
			e := h.ed
			k.edit(0)
			if !e.Modified() {
				t.Fatal("not modified after the first edit")
			}
			e.MarkSaved()
			if e.Modified() {
				t.Fatal("modified right after the save")
			}
			if !e.Undo() || !e.Modified() {
				t.Fatal("undo past the save point must be modified")
			}
			if !e.Redo() || e.Modified() {
				t.Fatal("redo back to the save point must be clean")
			}
			if !e.Undo() {
				t.Fatal("no undo")
			}
			k.edit(1) // a different edit: same depth as at the save
			if !e.Modified() {
				t.Fatal("new edit after undo looks clean")
			}
			e.Undo()
			if !e.Modified() {
				t.Fatal("the saved state is gone: still modified")
			}
		})
	}
}

// Undoing everything after a save made at the start leaves a clean tab, also
// after a branch (the saved state is reachable).
func TestSavePointAtStartStaysReachable(t *testing.T) {
	cs := gfx.NewCharset(false)
	h := newHarness(t, cs)
	e := h.ed
	e.MarkSaved()
	_ = cs.SetGlyph(65, [8]byte{1})
	e.Undo()
	_ = cs.SetGlyph(65, [8]byte{2})
	if !e.Modified() {
		t.Fatal("not modified")
	}
	e.Undo()
	if e.Modified() {
		t.Fatal("back at the saved state but modified")
	}
}
