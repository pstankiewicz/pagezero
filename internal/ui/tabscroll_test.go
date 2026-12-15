package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// manyTabsRig opens n files in one group of a narrow window.
func manyTabsRig(t *testing.T, n int) (*harness, *group) {
	t.Helper()
	files := map[string]string{"pagezero.toml": "name = \"many\"\n[[targets]]\nsources = [\"src/file_number_00.asm\"]\n"}
	for i := 0; i < n; i++ {
		files[fmt.Sprintf("src/file_number_%02d.asm", i)] = "\trts\n"
	}
	root := writeProject(t, files)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	h.size = image.Pt(700, 400)
	for i := 0; i < n; i++ {
		if !h.s.openPath(filepath.Join(root, "src", fmt.Sprintf("file_number_%02d.asm", i))) {
			t.Fatalf("cannot open file %d", i)
		}
	}
	h.frame()
	h.frame()
	return h, h.s.fgroup()
}

// inView reports whether tab i is wholly inside the part of the strip
// between the arrows.
func inView(g *group, i, arrow, w int) bool {
	r := g.rects[i]
	return r.Min.X >= arrow && r.Max.X <= w-arrow
}

func TestTabStripScrollsAndKeepsActiveInView(t *testing.T) {
	h, g := manyTabsRig(t, 30)
	w := g.sizePx.X
	arrow := 18
	last := len(g.tabs) - 1
	if g.active != last {
		t.Fatalf("active %d, want %d", g.active, last)
	}
	if g.scroll <= 0 {
		t.Fatal("strip did not scroll to the new tab")
	}
	if !inView(g, g.active, arrow, w) {
		t.Fatalf("active tab at %v is not in view (width %d)", g.rects[g.active], w)
	}
	// Ctrl+Tab wraps to the first tab and scrolls back to it.
	h.s.stepTab(1)
	h.frame()
	h.frame()
	if g.active != 0 || g.scroll != 0 || !inView(g, 0, arrow, w) {
		t.Fatalf("after Ctrl+Tab: active %d scroll %d rect %v", g.active, g.scroll, g.rects[0])
	}
	// Ctrl+Shift+Tab goes to the last again.
	h.s.stepTab(-1)
	h.frame()
	h.frame()
	if g.active != last || !inView(g, last, arrow, w) {
		t.Fatalf("after Ctrl+Shift+Tab: active %d rect %v", g.active, g.rects[last])
	}
	h.s.activate(g, 5)
	h.frame()
	h.frame()
	if !inView(g, 5, arrow, w) {
		t.Fatalf("tab 5 not brought into view: %v", g.rects[5])
	}
}

func TestTabStripWheelAndArrows(t *testing.T) {
	h, g := manyTabsRig(t, 30)
	h.s.activate(g, 0)
	h.frame()
	h.frame()
	if g.scroll != 0 {
		t.Fatalf("scroll %d, want 0", g.scroll)
	}
	scroll := func(x, y int, dx, dy float32) {
		h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(x), float32(y))})
		h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(float32(x), float32(y)), Scroll: f32.Pt(dx, dy)})
		h.frame()
		h.frame()
	}
	y := g.orgPx.Y + 10
	x := g.orgPx.X + g.sizePx.X/2
	scroll(x, y, 90, 0)
	if g.scroll != 90 {
		t.Fatalf("horizontal wheel: scroll %d, want 90", g.scroll)
	}
	scroll(x, y, 0, 30) // a plain wheel scrolls it too
	if g.scroll != 120 {
		t.Fatalf("vertical wheel: scroll %d, want 120", g.scroll)
	}
	scroll(x, y, -1000, 0)
	if g.scroll != 0 {
		t.Fatalf("scroll %d, want it clamped to 0", g.scroll)
	}
	if g.active != 0 {
		t.Fatalf("wheel changed the active tab to %d", g.active)
	}
	// The right arrow moves the strip, the left one moves it back.
	h.click(g.orgPx.X+g.sizePx.X-5, y)
	if g.scroll <= 0 {
		t.Fatal("right arrow did not scroll")
	}
	h.click(g.orgPx.X+5, y)
	if g.scroll != 0 {
		t.Fatalf("left arrow: scroll %d", g.scroll)
	}
	// Scrolling far right clamps at the end: the last tab ends at the arrow.
	scroll(x, y, 100000, 0)
	last := len(g.tabs) - 1
	if r := g.rects[last]; r.Max.X != g.sizePx.X-18 {
		t.Fatalf("last tab ends at %d, want %d", r.Max.X, g.sizePx.X-18)
	}
	// A click on a scrolled tab activates that very tab.
	r := g.rects[last-1]
	h.click(g.orgPx.X+(r.Min.X+r.Max.X)/2-10, y)
	if g.active != last-1 {
		t.Fatalf("clicked tab %d, active %d", last-1, g.active)
	}
}

// TestTabStripScreenshot renders a scrolled strip. It runs only with
// PZ_SHOTS=<dir>.
func TestTabStripScreenshot(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h, g := manyTabsRig(t, 30)
	h.s.activate(g, 12)
	h.frame()
	h.frame()
	h.shot(t, dir, "tabstrip-scrolled.png")
}

func TestTabStripNoScrollWhenTabsFit(t *testing.T) {
	h, g := manyTabsRig(t, 3)
	h.s.activate(g, 0)
	h.frame()
	if g.scroll != 0 || g.scrollShown != nil {
		t.Fatalf("scroll %d shown %v with few tabs", g.scroll, g.scrollShown)
	}
}
