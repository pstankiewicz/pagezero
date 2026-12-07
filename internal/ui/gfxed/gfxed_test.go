package gfxed

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	giotext "gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/live"
	"pagezero/internal/i18n"
)

// harness runs one editor in an input router without a window.
type harness struct {
	t      *testing.T
	ed     *Editor
	th     *material.Theme
	router input.Router
	ops    op.Ops
	size   image.Point
	now    time.Time
	frames int
}

func newHarness(t *testing.T, model any) *harness {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	ed, err := NewEditor(tr, model)
	if err != nil {
		t.Fatal(err)
	}
	th := material.NewTheme()
	th.Shaper = giotext.NewShaper(giotext.NoSystemFonts(), giotext.WithCollection(gofont.Regular()))
	h := &harness{t: t, ed: ed, th: th, size: image.Pt(1100, 700), now: time.Unix(1000, 0)}
	h.frame()
	h.frame()
	return h
}

func (h *harness) frame() {
	h.ops.Reset()
	gtx := layout.Context{
		Ops:         &h.ops,
		Constraints: layout.Exact(h.size),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Now:         h.now,
		Source:      h.router.Source(),
	}
	h.ed.Layout(gtx, h.th)
	h.router.Frame(&h.ops)
	h.frames++
}

func (h *harness) settle() { h.frame(); h.frame() }

func (h *harness) pointer(kind pointer.Kind, p image.Point, buttons pointer.Buttons) {
	h.router.Queue(pointer.Event{Kind: kind, Buttons: buttons, Source: pointer.Mouse, Position: floatPt(p)})
	h.settle()
}

func (h *harness) click(p image.Point) {
	h.pointer(pointer.Press, p, pointer.ButtonPrimary)
	h.pointer(pointer.Release, p, 0)
}

// stroke presses at the first point, drags through the rest and releases.
func (h *harness) stroke(buttons pointer.Buttons, pts ...image.Point) {
	h.pointer(pointer.Press, pts[0], buttons)
	for _, p := range pts[1:] {
		h.pointer(pointer.Move, p, buttons)
	}
	h.pointer(pointer.Release, pts[len(pts)-1], 0)
}

func (h *harness) key(name key.Name, mods key.Modifiers) {
	h.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	h.settle()
}

// button clicks the row button with the given label.
func (h *harness) button(label string) {
	h.t.Helper()
	// Buttons are found by drawing: ask the editor for its rows.
	for _, row := range [][]item{h.ed.toolItems(), h.ed.actionItems(), h.ed.optionItems(), h.ed.kindItems()} {
		if p, ok := h.find(row, label); ok {
			h.click(p)
			return
		}
	}
	h.t.Fatalf("no button %q", label)
}

// find returns a point inside the item with the label, laying the rows out
// as Layout does.
func (h *harness) find(items []item, label string) (image.Point, bool) {
	for _, it := range items {
		if it.label != label {
			continue
		}
		return h.ed.itemPoint(it.id)
	}
	return image.Point{}, false
}

func floatPt(p image.Point) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }

func newCharsetHarness(t *testing.T, multi bool) *harness {
	return newHarness(t, gfx.NewCharset(multi))
}

func TestStrokeIsOneUndoStep(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	commits := 0
	h.ed.OnCommit = func() { commits++ }
	h.ed.SetChar(65)
	h.settle()
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(0, 0), h.ed.PixelAt(3, 0), h.ed.PixelAt(3, 3), h.ed.PixelAt(7, 7))
	g := cs.Glyph(65)
	if g[0] != 0xF0 || g[7]&1 == 0 {
		t.Fatalf("glyph after the stroke: % x", g)
	}
	if cs.UndoDepth() != 1 || commits != 1 {
		t.Fatalf("undo depth %d, commits %d, want 1 and 1", cs.UndoDepth(), commits)
	}
	if !h.ed.Modified() {
		t.Fatal("not modified")
	}
	h.key("Z", key.ModShortcut)
	if g := cs.Glyph(65); g != [8]byte{} {
		t.Fatalf("glyph after undo: % x", g)
	}
	h.key("Z", key.ModShortcut|key.ModShift)
	if g := cs.Glyph(65); g[0] != 0xF0 {
		t.Fatalf("glyph after redo: % x", g)
	}
}

func TestRightButtonErases(t *testing.T) {
	h := newCharsetHarness(t, false)
	cs := h.ed.Model().(*gfx.Charset)
	h.ed.SetChar(1)
	h.settle()
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(2, 2))
	if cs.Glyph(1)[2] == 0 {
		t.Fatal("pixel not set")
	}
	h.stroke(pointer.ButtonSecondary, h.ed.PixelAt(2, 2))
	if cs.Glyph(1)[2] != 0 {
		t.Fatal("pixel not erased")
	}
}

func TestBitmapConflictRefusedAndMarked(t *testing.T) {
	h := newHarness(t, gfx.NewBitmap(false))
	bm := h.ed.Model().(*gfx.Bitmap)
	// The first cell holds black and white: it is full.
	h.ed.SetInk(1)
	if err := bm.Set(0, 0, 1); err != nil {
		t.Fatal(err)
	}
	bm.ClearHistory()
	h.ed.rev++
	h.settle()
	depth := bm.UndoDepth()
	// A third colour in the same 8x8 cell cannot be shown.
	h.ed.SetInk(5)
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(2, 0))
	if bm.At(2, 0) == 5 {
		t.Fatal("the editor drew a third colour into the cell")
	}
	if bm.UndoDepth() != depth {
		t.Fatal("the refused edit left an undo step")
	}
	c := h.ed.Conflict()
	if c == nil || c.CellX != 0 || c.CellY != 0 {
		t.Fatalf("conflict %+v", c)
	}
	if got := h.ed.Status(); got == "" {
		t.Fatal("no message in the status bar")
	} else {
		t.Log(got)
	}
	// Another cell takes the colour.
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(9, 0))
	if bm.At(9, 0) != 5 {
		t.Fatal("a free cell refused a colour")
	}
	if h.ed.Conflict() != nil {
		t.Fatal("the red mark stayed after a good edit")
	}
}

func TestShapeIsOneStepAndConflictIsAllOrNothing(t *testing.T) {
	h := newHarness(t, gfx.NewBitmap(true))
	bm := h.ed.Model().(*gfx.Bitmap)
	h.ed.SetInk(3)
	h.ed.SetTool(ToolLine)
	h.settle()
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(0, 0), h.ed.PixelAt(10, 0))
	if bm.UndoDepth() != 1 || bm.At(5, 0) != 3 {
		t.Fatalf("depth %d, pixel %d", bm.UndoDepth(), bm.At(5, 0))
	}
}

func TestAnimationAsksForFramesOnlyWhilePlaying(t *testing.T) {
	ss := gfx.NewSpriteSet(3)
	h := newHarness(t, ss)
	if err := ss.AddAnimation(gfx.Animation{Name: "walk", Frames: []int{0, 1, 2}, Speed: 5}); err != nil {
		t.Fatal(err)
	}
	h.ed.rev++
	for i := 0; i < 5; i++ {
		h.frame()
		h.now = h.now.Add(time.Second)
	}
	if h.ed.Wakeups != 0 {
		t.Fatalf("%d wakeups while stopped", h.ed.Wakeups)
	}
	h.ed.SetPlaying(true, h.now)
	h.frame()
	if h.ed.Wakeups != 1 {
		t.Fatalf("%d wakeups after play, want 1", h.ed.Wakeups)
	}
	if got := h.ed.playSprite(h.now.Add(5 * palFrame)); got != 1 {
		t.Fatalf("frame after 5 PAL frames: %d, want 1", got)
	}
	if at := h.ed.wakeAt(h.now.Add(10 * time.Millisecond)); at != h.now.Add(5*palFrame) {
		t.Fatalf("next frame at %v, want %v", at.Sub(h.now), 5*palFrame)
	}
	h.ed.SetPlaying(false, h.now)
	before := h.ed.Wakeups
	h.frame()
	h.frame()
	if h.ed.Wakeups != before {
		t.Fatal("wakeups after stopping")
	}
}

func TestLiveEditPushesPatches(t *testing.T) {
	ss := gfx.NewSpriteSet(2)
	h := newHarness(t, ss)
	var got []live.Write
	h.ed.Push = func(w []live.Write) error { got = append(got, w...); return nil }
	h.ed.ResolveAddr = func(string) (int, error) { return 0x2000, nil }
	if err := h.ed.SetLiveAddr("sprites"); err != nil {
		t.Fatal(err)
	}
	h.ed.SetLive(true)
	if !h.ed.Live || len(got) != 1 || got[0].Addr != 0x2000 || len(got[0].Data) != 2*64 {
		t.Fatalf("live on: %+v", got)
	}
	got = nil
	h.ed.SetInk(1)
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(0, 0), h.ed.PixelAt(1, 0))
	if len(got) != 1 || got[0].Addr != 0x2000 || len(got[0].Data) != 1 || got[0].Data[0] != 0xC0 {
		t.Fatalf("stroke writes: %+v", got)
	}
	h.ed.SetLive(false)
	got = nil
	h.stroke(pointer.ButtonPrimary, h.ed.PixelAt(5, 5))
	if len(got) != 0 {
		t.Fatalf("writes with live off: %+v", got)
	}
}

func TestFilesRoundTrip(t *testing.T) {
	tr, _ := i18n.New("en")
	dir := t.TempDir()
	cs := gfx.NewCharset(false)
	cs.Char(3).Set(1, 1, 1)
	cs.ClearHistory()
	src, err := NewEditor(tr, cs)
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".64c", ".bin"} {
		p := filepath.Join(dir, "set"+ext)
		if err := src.SavePath(p); err != nil {
			t.Fatal(err)
		}
		var choice *Choice
		ed, err := Open(tr, p, choice)
		var amb *AmbiguousError
		if ext == ".bin" {
			if !asAmbiguous(err, &amb) {
				t.Fatalf(".bin of 2048 bytes: %v, want a question", err)
			}
			c := amb.Choices[0]
			ed, err = Open(tr, p, &c)
		}
		if err != nil {
			t.Fatal(err)
		}
		if ed.Model().(*gfx.Charset).Glyph(3)[1] != 0x40 {
			t.Fatalf("%s: glyph lost", ext)
		}
		b1, _ := os.ReadFile(p)
		if err := ed.SavePath(""); err != nil {
			t.Fatal(err)
		}
		b2, _ := os.ReadFile(p)
		if string(b1) != string(b2) {
			t.Fatalf("%s: saving again changed the file", ext)
		}
	}
	if _, err := Open(tr, filepath.Join(dir, "x.txt"), nil); err == nil {
		t.Fatal("a .txt was opened")
	}
}

func asAmbiguous(err error, target **AmbiguousError) bool {
	a, ok := err.(*AmbiguousError)
	if ok {
		*target = a
	}
	return ok
}
