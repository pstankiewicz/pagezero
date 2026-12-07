package gfxed

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/pointer"

	"pagezero/internal/gfx"
	"pagezero/internal/i18n"
)

func tr(t *testing.T) Translator {
	t.Helper()
	l, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func newTileHarness(t *testing.T) *harness {
	t.Helper()
	m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, 8, 6)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddChar(); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddTile(); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	return newHarness(t, m)
}

func rectPoint(r image.Rectangle, x, y int) image.Point { return r.Min.Add(image.Pt(x, y)) }

func TestTilesEditCharTileMapAndUndo(t *testing.T) {
	h := newTileHarness(t)
	m := h.ed.Model().(*gfx.TileMap)
	ts := &h.ed.tiles

	// Draw a pixel of character 0 on the character canvas.
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(0, 0), h.ed.PixelAt(3, 0))
	if g := m.Glyph(0); g[0] != 0xF0 {
		t.Fatalf("glyph %x", g)
	}

	// Select character 1 on the sheet and put it in cell (1,0) of tile 1.
	h.click(rectPoint(ts.sheetR, 8*ts.sheetZ+2, 2))
	if c, _, _, _ := h.ed.TileState(); c != 1 {
		t.Fatalf("char %d, want 1", c)
	}
	h.ed.SelectTile(1)
	h.settle()
	h.click(rectPoint(ts.tileR, 8*ts.tileZ+2, 2))
	if m.TileCell(1, 1, 0) != 1 {
		t.Fatal("tile cell not set")
	}

	// Put tile 1 on the map at (2,1): one undo step, undone by Undo.
	depth := m.UndoDepth()
	h.click(rectPoint(ts.mapR, 2*ts.mapCellPx+2, 1*8*2*ts.mapZoom+2))
	if m.MapCell(2, 1) != 1 || m.UndoDepth() != depth+1 {
		t.Fatalf("map cell %d depth %d->%d", m.MapCell(2, 1), depth, m.UndoDepth())
	}
	// A stroke over several cells is one step.
	depth = m.UndoDepth()
	h.stroke(pointer.ButtonPrimary, rectPoint(ts.mapR, 2, 2), rectPoint(ts.mapR, ts.mapCellPx+2, 2), rectPoint(ts.mapR, 2*ts.mapCellPx+2, 2))
	if m.UndoDepth() != depth+1 || m.MapCell(0, 0) != 1 || m.MapCell(2, 0) != 1 {
		t.Fatalf("stroke: depth %d->%d cells %d %d", depth, m.UndoDepth(), m.MapCell(0, 0), m.MapCell(2, 0))
	}
	h.ed.Undo()
	if m.MapCell(0, 0) != 0 {
		t.Fatal("undo did not clear the stroke")
	}
	// Secondary click picks the tile of a cell.
	h.ed.SelectTile(0)
	h.pointer(pointer.Press, rectPoint(ts.mapR, 2*ts.mapCellPx+2, 1*8*2*ts.mapZoom+2), pointer.ButtonSecondary)
	h.pointer(pointer.Release, rectPoint(ts.mapR, 2*ts.mapCellPx+2, 1*8*2*ts.mapZoom+2), 0)
	if _, tile, _, _ := h.ed.TileState(); tile != 1 {
		t.Fatalf("picked tile %d", tile)
	}
}

func TestTilesResizeAndStructure(t *testing.T) {
	h := newTileHarness(t)
	m := h.ed.Model().(*gfx.TileMap)
	h.ed.ResizeMap(2, -1)
	if w, hh := m.MapSize(); w != 10 || hh != 5 {
		t.Fatalf("map %dx%d", w, hh)
	}
	h.ed.Undo()
	if w, hh := m.MapSize(); w != 8 || hh != 6 {
		t.Fatalf("after undo %dx%d", w, hh)
	}
	n := m.Chars()
	h.ed.AddChar()
	h.ed.AddTile()
	if m.Chars() != n+1 || m.Tiles() != 3 {
		t.Fatalf("chars %d tiles %d", m.Chars(), m.Tiles())
	}
	h.ed.DeleteTile()
	h.ed.DeleteChar()
	if m.Chars() != n || m.Tiles() != 2 {
		t.Fatalf("chars %d tiles %d", m.Chars(), m.Tiles())
	}
	// The tile and map items are on the screen.
	for _, id := range []string{"tmwi", "tmfill", "tver"} {
		if _, ok := h.ed.itemPoint(id); !ok {
			t.Errorf("no button %s", id)
		}
	}
	// A version that cannot hold the project is refused with a reason.
	if err := m.SetMethod(gfx.ColourPerChar); err != nil {
		t.Fatal(err)
	}
	h.ed.NextVersion()
	if m.Version() == 7 && h.ed.Status() == "" {
		t.Fatal("neither a new version nor a reason")
	}
}

func TestTilesFileRoundTripAndExports(t *testing.T) {
	h := newTileHarness(t)
	m := h.ed.Model().(*gfx.TileMap)
	if err := m.SetMapCell(3, 2, 1); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	h.ed.Name = "x.ctm"
	if err := h.ed.SavePath(filepath.Join(dir, "x.ctm")); err != nil {
		t.Fatal(err)
	}
	ed, err := Open(tr(t), filepath.Join(dir, "x.ctm"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if ed.Kind != KindTiles || ed.Model().(*gfx.TileMap).MapCell(3, 2) != 1 {
		t.Fatal("round trip failed")
	}
	files, err := h.ed.ExportTileBins(filepath.Join(dir, "level.ctm"))
	if err != nil || len(files) != 4 {
		t.Fatalf("bins %v %v", files, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "level_map.bin")); len(b) != 8*6 {
		t.Fatalf("map.bin has %d bytes", len(b))
	}
	prg, err := h.ed.PRG()
	if err != nil || len(prg) < 2000 || prg[0] != 0x01 || prg[1] != 0x08 {
		t.Fatalf("prg %d bytes, %v", len(prg), err)
	}
}

func newFLIHarness(t *testing.T, mode gfx.FLIMode) *harness {
	return newHarness(t, gfx.NewFLI(mode))
}

func TestFLIDrawBugAndViews(t *testing.T) {
	h := newFLIHarness(t, gfx.IFLI)
	f := h.ed.Model().(*gfx.FLI)
	h.ed.SetInk(5)
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(20, 10), h.ed.PixelAt(22, 10))
	if f.At(20, 10) != 5 {
		t.Fatalf("pixel %d", f.At(20, 10))
	}
	if f.Frame() != 0 {
		t.Fatal("frame A not edited")
	}
	// The bug column refuses and says why.
	h.click(h.ed.PixelAt(2, 10))
	if f.At(2, 10) == 5 || h.ed.Status() == "" {
		t.Fatalf("bug column took a pixel; status %q", h.ed.Status())
	}
	// Frame B is edited on its own.
	h.ed.SetFLIPreview(FLIFrameB)
	h.settle()
	h.ed.SetInk(7)
	h.click(h.ed.PixelAt(30, 40))
	f.SetFrame(1)
	if f.At(30, 40) != 7 {
		t.Fatal("frame B not edited")
	}
	f.SetFrame(0)
	if f.At(30, 40) == 7 {
		t.Fatal("frame A changed")
	}
	// Blend and flicker only show.
	h.ed.SetFLIPreview(FLIBlend)
	h.settle()
	h.ed.SetInk(2)
	before := f.UndoDepth()
	h.click(h.ed.PixelAt(50, 50))
	if f.UndoDepth() != before || h.ed.Status() == "" {
		t.Fatal("a preview view took a stroke")
	}
	// Editor view of lines 197-199 can be chosen.
	h.ed.SetEditorView(true)
	h.settle()
	if !h.ed.EditorView() {
		t.Fatal("editor view off")
	}
}

func TestFLIFlickerAsksForFramesOnlyWhilePlaying(t *testing.T) {
	h := newFLIHarness(t, gfx.IFLI)
	w := h.ed.Wakeups
	h.settle()
	if h.ed.Wakeups != w {
		t.Fatal("frames asked for while idle")
	}
	h.ed.SetFLIPreview(FLIFlicker)
	h.settle()
	if h.ed.Wakeups == w {
		t.Fatal("flicker asked for no frames")
	}
	h.ed.SetFLIPreview(FLIFrameA)
	w = h.ed.Wakeups
	h.settle()
	if h.ed.Wakeups != w {
		t.Fatal("frames asked for after the flicker stopped")
	}
	// A mode without a second frame has no blend view.
	a := newFLIHarness(t, gfx.AFLI)
	a.ed.SetFLIPreview(FLIBlend)
	if a.ed.FLIPreview() != FLIFrameA {
		t.Fatal("AFLI took a blend view")
	}
}

func TestFLIAndNUFLIFiles(t *testing.T) {
	dir := t.TempDir()
	h := newFLIHarness(t, gfx.FLIMulti)
	h.ed.SetInk(6)
	h.click(h.ed.PixelAt(40, 100))
	for _, name := range []string{"a.fli", "a.bml"} {
		p := filepath.Join(dir, name)
		if err := h.ed.SavePath(p); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ed, err := Open(tr(t), p, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if ed.Kind != KindFLI || ed.Model().(*gfx.FLI).At(40, 100) != 6 {
			t.Fatalf("%s: round trip", name)
		}
	}
	// A format of another mode is refused.
	if err := h.ed.SavePath(filepath.Join(dir, "a.afl")); err == nil {
		t.Fatal("an FLI picture was saved as AFLI")
	}
	n, err := NewNUFLIEditor(tr(t))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "n.nuf")
	if err := n.SavePath(p); err != nil {
		t.Fatal(err)
	}
	back, err := Open(tr(t), p, nil)
	if err != nil || back.Kind != KindNUFLI {
		t.Fatalf("nufli: %v", err)
	}
	prg, err := back.PRG()
	if err != nil || len(prg) < 20000 {
		t.Fatalf("nufli prg: %d bytes, %v", len(prg), err)
	}
	// FLI displayer.
	if prg, err := h.ed.PRG(); err != nil || len(prg) < 17000 {
		t.Fatalf("fli prg: %d bytes, %v", len(prg), err)
	}
}

func TestPRGOfEveryKindAndTextC(t *testing.T) {
	tt := tr(t)
	dir := t.TempDir()
	rom := make([]byte, 2048)
	for _, m := range []any{gfx.NewBitmap(false), gfx.NewBitmap(true), gfx.NewCharset(false), gfx.NewTextScreen(gfx.TextECM), gfx.NewTextScreen(gfx.TextStandard), gfx.NewSpriteSet(2)} {
		ed, err := NewEditor(tt, m)
		if err != nil {
			t.Fatal(err)
		}
		ed.SetFonts([]Font{{Name: "mine", Data: rom}})
		p := filepath.Join(dir, "k.prg")
		if err := ed.ExportPRG(p); err != nil {
			t.Fatalf("%T: %v", m, err)
		}
		if b, _ := os.ReadFile(p); len(b) < 100 || b[0] != 1 || b[1] != 8 {
			t.Fatalf("%T: bad program", m)
		}
	}
	ts := gfx.NewTextScreen(gfx.TextStandard)
	ed, _ := NewEditor(tt, ts)
	ed.SetFonts([]Font{{Name: "ROM", Data: rom, ROM: true}})
	cp := filepath.Join(dir, "my screen.c")
	if err := ed.ExportC(cp); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(cp)
	if !contains(b, "my_screen_screen") || contains(b, "_charset") {
		t.Fatalf("C source:\n%.300s", b)
	}
	ed.SetFonts([]Font{{Name: "mine", Data: rom}})
	if err := ed.ExportC(cp); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(cp)
	if !contains(b, "_charset") {
		t.Fatal("own charset left out")
	}
	if CName(`C:\x\1 level-2.ctm`) != "_1_level_2" {
		t.Fatalf("name %q", CName(`C:\x\1 level-2.ctm`))
	}
}

func contains(b []byte, s string) bool {
	for i := 0; i+len(s) <= len(b); i++ {
		if string(b[i:i+len(s)]) == s {
			return true
		}
	}
	return false
}

func TestMultiplexerPanel(t *testing.T) {
	ss := gfx.NewSpriteSet(2)
	h := newHarness(t, ss)
	h.ed.SetMuxOpen(true)
	// Ten sprites on the same lines: more than 8.
	for i := 0; i < 10; i++ {
		h.ed.MuxAdd(i%2, 100)
	}
	h.settle()
	res := h.ed.MuxResult()
	if res == nil || res.Max != 10 || len(res.Over) != 1 {
		t.Fatalf("analysis %+v", res)
	}
	if res.Lines[101].Sprites != 10 || res.Lines[101].Left >= res.System.Cycles() {
		t.Fatalf("line 101: %+v", res.Lines[101])
	}
	// A click on the line selects its sprites.
	h.ed.MuxAdd(0, 200)
	h.settle()
	p, ok := h.ed.MuxGraphPoint(110)
	if !ok {
		t.Fatal("no graph")
	}
	h.click(p)
	if h.ed.MuxLine() != 110 {
		t.Fatalf("line %d", h.ed.MuxLine())
	}
	if hl := h.ed.MuxHighlighted(); len(hl) != 10 || hl[0] != 0 {
		t.Fatalf("highlighted %v", hl)
	}
	h.ed.MuxSetSystem(gfx.MuxNTSC)
	if r := h.ed.MuxResult(); r.System != gfx.MuxNTSC || len(r.Lines) != 263 || r.Lines[0].Left > 65 {
		t.Fatal("NTSC analysis")
	}
	// The displayer takes what fits in the 8 hardware sprites.
	if n := len(h.ed.SpritePlacements()); n != 8 {
		t.Fatalf("%d placements for the displayer", n)
	}
	// Moving and removing.
	h.ed.MuxSelect(0)
	h.ed.MuxMove(-30)
	if h.ed.MuxPlacements()[0].Y != 70 {
		t.Fatal("move")
	}
	h.ed.MuxRemove()
	if len(h.ed.MuxPlacements()) != 10 {
		t.Fatal("remove")
	}
}

func TestForkedViewsShareTheModelButNotTheState(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	commits := 0
	h.ed.OnCommit = func() { commits++ }
	v := h.ed.Fork()
	if v.Model() != h.ed.Model() {
		t.Fatal("a fork has another model")
	}
	v.SetZoom(5)
	v.SetTool(ToolLine)
	if h.ed.Zoom() == 5 || h.ed.CurrentTool() == ToolLine {
		t.Fatal("view state is shared")
	}
	// A change made in the fork reaches the owner's hooks once and shows in
	// the owner's next frame.
	v.FlipH()
	if err := v.Edit(func() error { return cs.Char(0).Set(0, 0, 1) }); err != nil {
		t.Fatal(err)
	}
	if commits != 1 {
		t.Fatalf("commits %d", commits)
	}
	rev := h.ed.Rev()
	h.settle()
	if h.ed.Rev() == rev {
		t.Fatal("the owner view did not notice the change")
	}
	// Undo from the owner is seen by the fork.
	h.ed.Undo()
	if cs.Glyph(0)[0] != 0 {
		t.Fatal("undo")
	}
	_ = time.Second
}
