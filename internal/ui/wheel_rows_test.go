package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/ide"
)

// A clickable row on top of a scrolling list must not stop the wheel: Gio
// stops hit-testing at the first area that does not pass events on, so an
// areaS row swallows the wheel whatever its kinds, and a rowS row passes it
// to the list below. A row that asks for pointer.Scroll gets it itself.
func TestRowOverListAndTheWheel(t *testing.T) {
	cases := []struct {
		name              string
		row               func(gtx layout.Context, tag *hit) []pointer.Event
		wantList, wantRow int
		wantPress         bool
	}{
		{"areaS press", func(gtx layout.Context, tag *hit) []pointer.Event {
			return areaS(gtx, tag, image.Rect(0, 20, 100, 40), pointer.Press, pointer.CursorPointer, sem{role: roleButton, label: "row"})
		}, 0, 0, true},
		{"rowS press", func(gtx layout.Context, tag *hit) []pointer.Event {
			return rowS(gtx, tag, image.Rect(0, 20, 100, 40), pointer.Press, pointer.CursorPointer, sem{role: roleButton, label: "row"})
		}, 1, 0, true},
		{"areaS press+scroll", func(gtx layout.Context, tag *hit) []pointer.Event {
			return areaS(gtx, tag, image.Rect(0, 20, 100, 40), pointer.Press|pointer.Scroll, pointer.CursorPointer, sem{role: roleButton, label: "row"})
		}, 0, 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var r input.Router
			var ops op.Ops
			var list, row hit
			gotList, gotRow, press := 0, 0, false
			frame := func() {
				ops.Reset()
				gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(100, 100)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: r.Source()}
				for _, pe := range area(gtx, &list, image.Rect(0, 0, 100, 100), pointer.Scroll, pointer.CursorDefault) {
					if pe.Kind == pointer.Scroll {
						gotList++
					}
				}
				for _, pe := range c.row(gtx, &row) {
					switch pe.Kind {
					case pointer.Scroll:
						gotRow++
					case pointer.Press:
						press = true
					}
				}
				r.Frame(&ops)
			}
			frame()
			at := f32.Pt(50, 30)
			r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
			frame()
			r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 40)})
			frame()
			r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at})
			frame()
			frame()
			if gotList != c.wantList || gotRow != c.wantRow || press != c.wantPress {
				t.Errorf("list got %d (want %d), row got %d (want %d), press %v (want %v)", gotList, c.wantList, gotRow, c.wantRow, press, c.wantPress)
			}
		})
	}
}

// wheelAt moves the mouse to p and turns the wheel there.
func (h *harness) wheelAt(p image.Point, dy float32) {
	h.t.Helper()
	at := f32.Pt(float32(p.X), float32(p.Y))
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
	h.frame()
	h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, dy)})
	h.frame()
	h.frame()
}

// rowNode returns the centre of the first clickable node with a role of the
// class whose bounds lie in r.
func (h *harness) rowNode(r image.Rectangle, role func(d input.SemanticDesc) bool) (image.Point, bool) {
	for _, n := range h.semNodes() {
		d := n.Desc
		if d.Gestures&input.ClickGesture != 0 && role(d) && d.Bounds.In(r) && d.Bounds.Dy() > 4 {
			return d.Bounds.Min.Add(d.Bounds.Max).Div(2), true
		}
	}
	return image.Point{}, false
}

// The wheel scrolls the lists with clickable rows when it turns over a row.
func TestExamplesRoutinesWheelKeepsSelectionAndClickSelects(t *testing.T) {
	win := image.Rect(0, 0, 1000, 330)
	isTab := func(d input.SemanticDesc) bool { return d.Class == roleTab }
	for _, name := range []string{"examples", "routines"} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, "", nil)
			h.size = win.Size()
			sel, top := &h.s.exw.sel, &h.s.exw.list.top
			if name == "routines" {
				h.s.openRoutines()
				sel, top = &h.s.rw.sel, &h.s.rw.list.top
			} else {
				h.s.openExamples()
			}
			h.frame()
			h.frame()
			p, ok := h.rowNode(win, isTab)
			if !ok {
				t.Fatal("no row on screen")
			}
			h.wheelAt(p, 400)
			if *top == 0 || *sel != 0 {
				t.Fatalf("wheel: top %d (want >0), sel %d (want 0)", *top, *sel)
			}
			p, ok = h.rowNode(win, isTab)
			if !ok {
				t.Fatal("no row on screen after the wheel")
			}
			h.click(p.X, p.Y)
			h.frame()
			if *sel == 0 {
				t.Fatal("click did not select the row")
			}
		})
	}
}

func TestWheelScrollsListsOverTheirRows(t *testing.T) {
	win := image.Rect(0, 0, 1000, 700)
	isTab := func(d input.SemanticDesc) bool { return d.Class == roleTab }
	isBtn := func(d input.SemanticDesc) bool { return d.Class == roleButton && d.Label != "" }
	cases := []struct {
		name   string
		open   func(h *harness)
		isRow  func(d input.SemanticDesc) bool
		region func(h *harness) image.Rectangle
		offset func(h *harness) int
	}{
		{"encyclopedia", func(h *harness) { h.s.openEncyclopedia("") }, isTab,
			func(h *harness) image.Rectangle { return win },
			func(h *harness) int { return h.s.enc.listTop }},
		{"palette", func(h *harness) { h.s.runCommand(ide.CmdViewPalette) }, isBtn,
			func(h *harness) image.Rectangle { return h.s.pal.boxed },
			func(h *harness) int { return h.s.pal.top }},
		{"examples", func(h *harness) { h.s.openExamples() }, isTab,
			func(h *harness) image.Rectangle { return win },
			func(h *harness) int { return h.s.exw.list.top }},
		{"routines", func(h *harness) { h.s.openRoutines() }, isTab,
			func(h *harness) image.Rectangle { return win },
			func(h *harness) int { return h.s.rw.list.top }},
		{"settings", func(h *harness) {
			h.s.openSettings()
			for i := 0; i < 30; i++ {
				h.s.setd.rows = append(h.s.setd.rows, setRow{kind: setToolsLink})
				h.s.setd.hits = append(h.s.setd.hits, new(hit))
			}
		}, func(d input.SemanticDesc) bool { return true },
			func(h *harness) image.Rectangle { return win.Inset(100) },
			func(h *harness) int { return h.s.setd.top }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, "", nil)
			h.size = win.Size()
			if c.name == "routines" {
				// Ten routines fit a tall window: shorten it so the list overflows.
				h.size = image.Pt(1000, 330)
			}
			c.open(h)
			h.frame()
			h.frame()
			p, ok := h.rowNode(c.region(h), c.isRow)
			if !ok {
				t.Fatal("no row on screen")
			}
			before := c.offset(h)
			h.wheelAt(p, 400)
			if c.offset(h) <= before {
				t.Fatalf("the wheel over a row did not scroll: %d -> %d", before, c.offset(h))
			}
		})
	}
}

// A link inside an Encyclopedia entry is a row over the entry's scroll
// area: the wheel over it scrolls the entry. No shipped entry shows a link
// in a short window, so one is put into the laid out rows.
func TestEncyclopediaLinkPassesTheWheel(t *testing.T) {
	h := newHarness(t, "", nil)
	h.size = image.Pt(1100, 300)
	h.s.openEncyclopedia("")
	w := &h.s.enc
	h.frame()
	h.frame()
	if len(w.rows) <= w.page+2 {
		t.Fatalf("entry %q does not overflow: %d rows, page %d", w.cur, len(w.rows), w.page)
	}
	w.rows[w.top+1] = encRow{kind: encText, segs: []encSeg{{col: 0, text: "LINKTEXT", link: "x", end: 80}}}
	h.frame()
	h.frame()
	for _, n := range h.semNodes() {
		d := n.Desc
		if d.Class == roleButton && d.Label == "LINKTEXT" {
			before := w.top
			h.wheelAt(d.Bounds.Min.Add(d.Bounds.Max).Div(2), 400)
			if w.top <= before {
				t.Fatalf("the wheel over a link did not scroll: %d -> %d", before, w.top)
			}
			return
		}
	}
	t.Fatal("the link is not on screen")
}

// The thin scroll bar can be dragged by its wider hit area, and the drag
// does not move the selection.
func TestListScrollBarDrags(t *testing.T) {
	win := image.Rect(0, 0, 1000, 330)
	isTab := func(d input.SemanticDesc) bool { return d.Class == roleTab }
	for _, name := range []string{"examples", "routines"} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, "", nil)
			h.size = win.Size()
			sel, top := &h.s.exw.sel, &h.s.exw.list.top
			if name == "routines" {
				h.s.openRoutines()
				sel, top = &h.s.rw.sel, &h.s.rw.list.top
			} else {
				h.s.openExamples()
			}
			h.frame()
			h.frame()
			var row image.Rectangle
			for _, n := range h.semNodes() {
				if isTab(n.Desc) && n.Desc.Bounds.In(win) {
					row = n.Desc.Bounds
					break
				}
			}
			if row.Empty() {
				t.Fatal("no row on screen")
			}
			// 8 px left of the row's right edge is inside the 12 dp area
			// but outside the 3 dp indicator.
			x, y := row.Max.X-8, row.Min.Y+row.Dy()/2
			at := func(dy int) f32.Point { return f32.Pt(float32(x), float32(y+dy)) }
			h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at(0)})
			h.frame()
			h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: at(0)})
			h.frame()
			h.router.Queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: at(120)})
			h.frame()
			h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(120)})
			h.frame()
			h.frame()
			if *top == 0 || *sel != 0 {
				t.Fatalf("drag: top %d (want >0), sel %d (want 0)", *top, *sel)
			}
		})
	}
}
