package ui

import (
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// The menus must follow the pointer on the very next frame: the frame that
// handles a pointer move draws exactly one highlighted row (the one under
// the pointer) and one highlighted title. These tests run one frame per
// input and look at what that frame painted (popup.lit, menuState.litTitles).

func (h *harness) queueMove(p image.Point) {
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
}

// newMenuHarness is a window tall enough for every menu to fit.
func newMenuHarness(t *testing.T) *harness {
	h := newHarness(t, "", nil)
	h.size = image.Pt(1280, 1000)
	h.frame()
	h.frame()
	return h
}

func center(r image.Rectangle) image.Point {
	return image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
}

// openMenuByClick clicks a title of the bar and returns the open popup.
func openMenuByClick(t *testing.T, h *harness, title int) *popup {
	t.Helper()
	h.click(center(h.s.menu.rects[title]).X, center(h.s.menu.rects[title]).Y)
	if h.s.menu.pop == nil || h.s.menu.open != title {
		t.Fatalf("menu %d did not open", title)
	}
	return h.s.menu.pop
}

// enabledRows lists the rows of a popup that can be highlighted.
func enabledRows(s *state, p *popup) []int {
	var out []int
	for i, it := range p.items {
		if s.enabledItem(it) && it.sub == nil {
			out = append(out, i)
		}
	}
	return out
}

func wantLit(t *testing.T, what string, p *popup, rows ...int) {
	t.Helper()
	if !slices.Equal(p.lit, rows) {
		t.Fatalf("%s: rows painted highlighted %v, want %v", what, p.lit, rows)
	}
	want := -1
	if len(rows) == 1 {
		want = rows[0]
	}
	if p.sel != want {
		t.Fatalf("%s: sel %d, want %d", what, p.sel, want)
	}
}

func TestMenuHighlightFollowsPointerOnTheNextFrame(t *testing.T) {
	h := newMenuHarness(t)
	p := openMenuByClick(t, h, 0) // File
	rows := enabledRows(h.s, p)
	if len(rows) < 4 {
		t.Fatalf("File has %d enabled rows", len(rows))
	}
	// Down the menu, one move per frame.
	for _, i := range rows {
		h.queueMove(center(p.rects[i]))
		h.frame()
		wantLit(t, "moving down", p, i)
	}
	// And back up.
	for k := len(rows) - 1; k >= 0; k-- {
		h.queueMove(center(p.rects[rows[k]]))
		h.frame()
		wantLit(t, "moving up", p, rows[k])
	}
	// Several moves between two frames: the last position wins, in either
	// direction.
	for _, i := range rows[:4] {
		h.queueMove(center(p.rects[i]))
	}
	h.frame()
	wantLit(t, "fast move down", p, rows[3])
	for k := 3; k >= 0; k-- {
		h.queueMove(center(p.rects[rows[k]]))
	}
	h.frame()
	wantLit(t, "fast move up", p, rows[0])
}

func TestMenuLeavingARowClearsIt(t *testing.T) {
	h := newMenuHarness(t)
	p := openMenuByClick(t, h, 0) // File
	rows := enabledRows(h.s, p)
	h.queueMove(center(p.rects[rows[0]]))
	h.frame()
	wantLit(t, "on a row", p, rows[0])
	// Out of the menu, onto the window below it.
	h.queueMove(image.Pt(h.size.X-5, h.size.Y-5))
	h.frame()
	wantLit(t, "outside the menu", p)
	// Onto a separator.
	h.queueMove(center(p.rects[rows[0]]))
	h.frame()
	sep := -1
	for i, it := range p.items {
		if it.sep {
			sep = i
			break
		}
	}
	h.queueMove(center(p.rects[sep]))
	h.frame()
	wantLit(t, "on a separator", p)
	// Onto a greyed out row (Save with no file open is enabled, Export
	// Project without a project is not).
	dis := -1
	for i, it := range p.items {
		if !it.sep && !h.s.enabledItem(it) {
			dis = i
			break
		}
	}
	if dis < 0 {
		t.Fatal("no greyed out row in File")
	}
	h.queueMove(center(p.rects[rows[0]]))
	h.frame()
	h.queueMove(center(p.rects[dis]))
	h.frame()
	wantLit(t, "on a greyed out row", p)
	// Back onto the bar.
	h.queueMove(center(p.rects[rows[0]]))
	h.frame()
	h.queueMove(center(h.s.menu.rects[0]))
	h.frame()
	wantLit(t, "on the bar", p)
}

func TestMenuKeyboardAndPointerShareOneHighlight(t *testing.T) {
	h := newMenuHarness(t)
	p := openMenuByClick(t, h, 0) // File
	rows := enabledRows(h.s, p)
	h.queueMove(center(p.rects[rows[1]]))
	h.frame()
	wantLit(t, "hover", p, rows[1])
	// Down moves from the hovered row, in the same frame.
	h.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
	h.frame()
	next := firstEnabled(h.s, p.items, rows[1]+1, 1)
	wantLit(t, "Down", p, next)
	// The pointer takes it back when it moves to another row.
	h.queueMove(center(p.rects[rows[3]]))
	h.frame()
	wantLit(t, "hover after Down", p, rows[3])
}

func TestMenuBarSwitchesByHoverOnTheNextFrame(t *testing.T) {
	h := newMenuHarness(t)
	m := &h.s.menu
	openMenuByClick(t, h, 0)
	for i := 1; i < 5; i++ {
		h.queueMove(center(m.rects[i]))
		h.frame()
		if m.open != i || !slices.Equal(m.litTitles, []int{i}) {
			t.Fatalf("hover on title %d: open %d, titles painted %v", i, m.open, m.litTitles)
		}
		if m.pop == nil || len(m.pop.lit) != 0 {
			t.Fatalf("hover on title %d: the new menu is not drawn clean", i)
		}
	}
	// A fast sweep between two frames, both ways.
	for i := 5; i < 9; i++ {
		h.queueMove(center(m.rects[i]))
	}
	h.frame()
	if m.open != 8 || !slices.Equal(m.litTitles, []int{8}) {
		t.Fatalf("sweep right: open %d, titles painted %v", m.open, m.litTitles)
	}
	for i := 7; i >= 2; i-- {
		h.queueMove(center(m.rects[i]))
	}
	h.frame()
	if m.open != 2 || !slices.Equal(m.litTitles, []int{2}) {
		t.Fatalf("sweep left: open %d, titles painted %v", m.open, m.litTitles)
	}
	// Without an open menu, hovering a title does not open it.
	h.s.closeMenus()
	h.frame()
	h.queueMove(center(m.rects[4]))
	h.frame()
	if m.pop != nil || len(m.litTitles) != 0 {
		t.Fatalf("hover without an open menu: open %v, titles painted %v", m.pop != nil, m.litTitles)
	}
}

func TestMenuBarKeyboardHighlightOnTheSameFrame(t *testing.T) {
	h := newMenuHarness(t)
	m := &h.s.menu
	h.s.focusMenuBar()
	h.frame()
	h.frame()
	h.router.Queue(key.Event{Name: key.NameRightArrow, State: key.Press})
	h.frame()
	if m.hot != 1 || !slices.Equal(m.litTitles, []int{1}) {
		t.Fatalf("Right: hot %d, titles painted %v", m.hot, m.litTitles)
	}
	h.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
	h.frame()
	h.router.Queue(key.Event{Name: key.NameRightArrow, State: key.Press})
	h.frame()
	if m.open != 2 || !slices.Equal(m.litTitles, []int{2}) {
		t.Fatalf("Right in a menu: open %d, titles painted %v", m.open, m.litTitles)
	}
}

// A pointer move inside the row that is already highlighted asks for no
// frame: an open menu costs nothing while the pointer rests or wiggles in a
// row. A move to another row asks for one at once.
func TestMenuPointerFramesOnlyOnChange(t *testing.T) {
	h := newMenuHarness(t)
	p := openMenuByClick(t, h, 0)
	rows := enabledRows(h.s, p)
	c := center(p.rects[rows[0]])
	h.queueMove(c)
	h.frame()
	h.frame()
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a frame is due with no input")
	}
	h.queueMove(c.Add(image.Pt(3, 1)))
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a move inside the same row asked for a frame")
	}
	h.frame()
	h.queueMove(center(p.rects[rows[1]]))
	if _, ok := h.router.WakeupTime(); !ok {
		t.Fatal("a move to another row did not ask for a frame")
	}
	h.frame()
	wantLit(t, "next row", p, rows[1])
}

// A menu taller than the window stays below the bar, so the titles stay
// reachable, and scrolls: with the wheel and to the row of the keyboard.
func TestTallMenuKeepsTheBarAndScrolls(t *testing.T) {
	h := newHarness(t, "", nil)
	h.size = image.Pt(900, 400)
	h.frame()
	m := &h.s.menu
	dbg := -1
	for i, n := range m.titles {
		if n == "Debug" {
			dbg = i
		}
	}
	p := openMenuByClick(t, h, dbg)
	bar := m.rects[dbg].Max.Y
	if p.at.Y < bar {
		t.Fatalf("the menu starts at %d, over the bar (%d)", p.at.Y, bar)
	}
	last := len(p.items) - 1
	if p.rects[last].Min.Y < h.size.Y {
		t.Fatal("the Debug menu fits; make the window smaller")
	}
	// The wheel scrolls it to the end.
	h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(float32(center(p.rects[0]).X), float32(bar+40)), Scroll: f32.Pt(0, 5000)})
	h.frame()
	if p.scroll == 0 || p.rects[last].Max.Y > h.size.Y {
		t.Fatalf("wheel: scroll %d, last row at %v", p.scroll, p.rects[last])
	}
	// Home goes back to the top, in view.
	h.router.Queue(key.Event{Name: key.NameHome, State: key.Press})
	h.frame()
	first := firstEnabled(h.s, p.items, 0, 1)
	if p.sel != first || p.rects[first].Min.Y < bar {
		t.Fatalf("Home: sel %d at %v, scroll %d", p.sel, p.rects[first], p.scroll)
	}
	// End shows the last enabled row (Timeline Clear is greyed out without a
	// session, so whatever End picks must be in view).
	h.router.Queue(key.Event{Name: key.NameEnd, State: key.Press})
	h.frame()
	if p.sel < 0 || p.rects[p.sel].Max.Y > h.size.Y || p.rects[p.sel].Min.Y < bar {
		t.Fatalf("End: sel %d at %v", p.sel, p.sel)
	}
	// The titles still switch by hover.
	h.queueMove(center(m.rects[0]))
	h.frame()
	if m.open != 0 {
		t.Fatalf("hover on File with Debug open: open %d", m.open)
	}
}
