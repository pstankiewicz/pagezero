package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"pagezero/internal/machine"
	"pagezero/internal/memmap"
)

const mmSrc = "* = $c000\r\n        lda #0\r\n        rts\r\n"

func mmRig(t *testing.T, src string) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         src,
	})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	mm := &h.s.mm
	mm.mach = machine.C64
	mm.lo, mm.hi = 0, 0x10000
	mm.m = memmap.Build(memmap.Input{Machine: machine.C64, LoadAddress: 0xC000, Size: 0x2000})
	mm.m.Segments[0].File, mm.m.Segments[0].Line, mm.m.Segments[0].EndLine = "a.asm", 2, 3
	mm.m.Segments[0].Name = "main"
	mm.built = true
	return h
}

func TestMemmapHiddenComputesNothing(t *testing.T) {
	h := newHarness(t, "", nil)
	h.frame()
	if h.s.mm.visible || h.s.mm.m != nil {
		t.Fatal("the map exists while the panel is hidden")
	}
	h.s.toggleMemmap()
	h.frame()
	if h.s.mm.m != nil {
		t.Fatal("a map without a build")
	}
	h.s.toggleMemmap()
	if h.s.mm.m != nil || h.s.mm.visible {
		t.Fatal("hiding keeps the map")
	}
}

func TestMemmapDragRewritesTheOriginAndUndoes(t *testing.T) {
	h := mmRig(t, mmSrc)
	h.s.memmapDrag(0, 0x0900)
	od, err := h.s.openFile(filepath.Join(h.s.ws.Project.Root, "a.asm"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(od.doc.Buf.Bytes()); !strings.HasPrefix(got, "* = $0900\n") {
		t.Fatalf("buffer: %q (note %q)", got, h.s.mm.note)
	}
	if _, ok := od.doc.Buf.Undo(); !ok {
		t.Fatal("nothing to undo")
	}
	if got := string(od.doc.Buf.Bytes()); !strings.HasPrefix(got, "* = $c000\n") {
		t.Fatalf("after undo: %q", got)
	}
}

func TestMemmapDragRefusals(t *testing.T) {
	h := mmRig(t, "* = base+2\n lda #0\n rts\n")
	h.s.memmapDrag(0, 0x0900)
	if !strings.Contains(h.s.mm.note, "Cannot move main") || !strings.Contains(h.s.mm.note, "expression") {
		t.Fatalf("note %q", h.s.mm.note)
	}
	od, _ := h.s.openFile(filepath.Join(h.s.ws.Project.Root, "a.asm"))
	if od.doc.Buf.Modified() {
		t.Fatal("a refused drag changed the text")
	}
	h.s.mm.m.Segments[0].File = ""
	h.s.memmapDrag(0, 0x0900)
	if h.s.mm.note != "This segment has no source line." {
		t.Fatalf("note %q", h.s.mm.note)
	}
}

func TestMemmapPanelHoverAndDrag(t *testing.T) {
	h := mmRig(t, mmSrc)
	h.s.setGuide(false, false) // the hint toast floats over the panel's right end
	h.s.mm.visible = true
	h.frame()
	mm := &h.s.mm
	send := func(x, y int, k pointer.Kind) {
		h.router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Position: f32.Pt(float32(x), float32(y)), Buttons: pointer.ButtonPrimary})
		h.frame()
		h.frame()
	}
	// Find the panel's top: the first row where the pointer is over it.
	top := -1
	for y := 0; y < h.size.Y && top < 0; y++ {
		h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(h.s.mainOrg.X+100), float32(y))})
		h.frame()
		h.frame()
		if mm.hoverOn {
			top = y
		}
	}
	if top < 0 {
		t.Fatal("the pointer never reached the panel")
	}
	seg := mm.m.Segments[0]
	x := h.s.mainOrg.X + mm.bar.Min.X + int(int64(seg.Start)*int64(mm.bar.Dx())/0x10000) + 1
	y := top + mm.bar.Min.Y + mm.bar.Dy()/2
	send(x, y, pointer.Move)
	if mm.hover != 0 {
		t.Fatalf("hover = %d at (%d,%d), bar %v, top %d", mm.hover, x, y, mm.bar, top)
	}
	h.frame() // draws the tooltip

	send(x, y, pointer.Press)
	send(x-40, y, pointer.Move) // with the button down: a drag
	if !mm.press.dragging || mm.press.to >= seg.Start {
		t.Fatalf("press %+v", mm.press)
	}
	h.frame() // draws the ghost
	send(x-40, y, pointer.Release)
	od, _ := h.s.openFile(filepath.Join(h.s.ws.Project.Root, "a.asm"))
	if got := string(od.doc.Buf.Bytes()); strings.HasPrefix(got, "* = $c000") || !strings.HasPrefix(got, "* = $") {
		t.Fatalf("buffer after the drag: %q (note %q)", got, mm.note)
	}
}

func TestMemmapZoom(t *testing.T) {
	var mm memmapUI
	mm.mach = machine.C64
	mm.lo, mm.hi = 0, 0x10000
	mm.zoom(0.5, 0x8000)
	if mm.hi-mm.lo != 0x8000 || mm.lo != 0x4000 {
		t.Fatalf("zoom in: %04X-%04X", mm.lo, mm.hi)
	}
	for i := 0; i < 60; i++ {
		mm.zoom(0.5, 0x8000)
	}
	if mm.hi-mm.lo != memmapMinSpan {
		t.Fatalf("minimum span: %d", mm.hi-mm.lo)
	}
	for i := 0; i < 60; i++ {
		mm.zoom(2, 0x10)
	}
	if mm.lo != 0 || mm.hi != 0x10000 {
		t.Fatalf("zoom out: %04X-%04X", mm.lo, mm.hi)
	}
	mm.zoom(0.25, 0xFFFF)
	if mm.hi != 0x10000 || mm.lo >= mm.hi {
		t.Fatalf("at the top: %04X-%04X", mm.lo, mm.hi)
	}
}
