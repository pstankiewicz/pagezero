package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/key"

	"image"
	"pagezero/internal/localhist"
	"testing"

	"pagezero/internal/ide"
)

// TestStackedBottomPanelsKeepEditorFloor opens the scratchpad, bookmarks and
// local history together: the editors keep their tab strip and about five
// lines at both sizes.
func TestStackedBottomPanelsKeepEditorFloor(t *testing.T) {
	for _, size := range []image.Point{{1280, 800}, {600, 600}} {
		h := bmProject(t, "en")
		h.size = size
		h.s.runCommand(ide.CmdViewScratchpad)
		h.s.runCommand(ide.CmdViewBookmarks)
		h.s.runCommand(ide.CmdFileLocalHistory)
		h.frame()
		h.frame()
		open := 0
		for _, v := range []bool{h.s.pad.visible, h.s.bm.visible, h.s.lh.p.visible} {
			if v {
				open++
			}
		}
		if open < 2 {
			t.Fatalf("%v: panels pad %v bm %v lh %v", size, h.s.pad.visible, h.s.bm.visible, h.s.lh.p.visible)
		}
		got := h.s.toasts.gridBottom - h.s.mainOrg.Y
		if min := 150; got < min {
			t.Errorf("%v: the editors are %d px high, want at least %d", size, got, min)
		}
	}
}

// stackedPanels opens the scratchpad, bookmarks (many) and local history
// (many versions) together in a 600x600 window.
func stackedPanels(t *testing.T) *harness {
	h := bmProject(t, "en")
	for i := 1; i <= 30; i++ {
		h.bm().Set("main.asm", i, "")
	}
	h.size = image.Pt(600, 601)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	h.s.runCommand(ide.CmdFileLocalHistory)
	h.frame()
	h.frame()
	p := &h.s.lh.p
	p.vers, p.loaded = nil, true
	for i := 0; i < 30; i++ {
		p.vers = append(p.vers, localhist.Version{Time: time.Unix(int64(1000*i), 0), Hash: fmt.Sprint(i), Size: 10 + i})
	}
	h.frame()
	return h
}

// TestCappedPanelsScrollAtSmallSize checks at 600x600 with three panels open
// that the cut panels keep the selected row in view whichever way the
// selection moves, and that the scratchpad input stays inside its panel.
func TestCappedPanelsScrollAtSmallSize(t *testing.T) {
	h := stackedPanels(t)
	bm, lh, pad := &h.s.bm, &h.s.lh.p, &h.s.pad
	if bm.vis < 1 || lh.vis < 1 || bm.vis >= bmPanelRows && lh.vis >= lhRows {
		t.Fatalf("rows fit: bookmarks %d (of %d), history %d (of %d): expected a shrunk panel", bm.vis, bmPanelRows, lh.vis, lhRows)
	}
	if pad.rects.input.Empty() || pad.rects.input.Max.Y > pad.rects.out.Max.Y {
		t.Fatalf("scratchpad input %v outside the panel (%v)", pad.rects.input, pad.rects.out)
	}
	seen := map[int]bool{}
	check := func(name string, sel, top, vis int) {
		t.Helper()
		if sel < top || sel >= top+vis {
			t.Fatalf("%s: row %d selected but rows %d..%d show", name, sel, top, top+vis-1)
		}
		seen[sel] = true
	}
	bm.focusReq = true
	h.frame()
	for i := 0; i < 29; i++ {
		h.press(key.NameDownArrow, 0)
		h.frame()
		check("bookmarks down", bm.sel, bm.top, bm.vis)
	}
	if bm.sel != 29 {
		t.Fatalf("bookmarks: reached row %d of 30", bm.sel)
	}
	h.press(key.NameHome, 0)
	h.frame()
	check("bookmarks home", bm.sel, bm.top, bm.vis)
	h.press(key.NamePageDown, 0)
	h.frame()
	check("bookmarks page down", bm.sel, bm.top, bm.vis)

	lh.focusReq = true
	h.frame()
	for i := 0; i < 29; i++ {
		h.press(key.NameDownArrow, 0)
		h.frame()
		check("history down", lh.sel, lh.top, lh.vis)
	}
	if lh.sel != 29 {
		t.Fatalf("history: reached version %d of 30", lh.sel)
	}
	// A taller window shows more rows and the selection stays in view.
	h.size = image.Pt(600, 900)
	h.frame()
	check("history after growing", lh.sel, lh.top, lh.vis)
	h.size = image.Pt(600, 600)
	h.frame()
	check("history after shrinking", lh.sel, lh.top, lh.vis)
}

// TestScratchpadInputStaysInShortPanel checks that a short panel drops the
// buttons rather than the input.
func TestScratchpadInputStaysInShortPanel(t *testing.T) {
	h := padHarness(t)
	h.size = image.Pt(600, 330)
	h.frame()
	h.frame()
	p := &h.s.pad
	if !p.rects.run.Empty() {
		t.Fatalf("buttons still drawn in a short panel: %v", p.rects.run)
	}
	if p.rects.input.Empty() || p.rects.input.Max.Y > p.rects.out.Max.Y {
		t.Fatalf("input %v outside the panel (%v)", p.rects.input, p.rects.out)
	}
}

// With three panels in a 600x600 window the last one has no room: it is
// never drawn at zero height or given the keyboard. The first strip closes,
// the status line names both, and every open panel then has room.
func TestStarvedPanelNeverTakesFocusAndOneClosesWithAStatus(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(600, 600)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	h.s.runCommand(ide.CmdFileLocalHistory)
	for range 4 {
		h.frame()
	}
	s := h.s
	if s.pad.visible {
		t.Error("the oldest strip (scratchpad) stayed open")
	}
	if !s.bm.visible || !s.lh.p.visible {
		t.Fatalf("bookmarks %v history %v", s.bm.visible, s.lh.p.visible)
	}
	if want := "closed Scratchpad"; !strings.Contains(s.status, want) || !strings.Contains(s.status, "Local History") {
		t.Errorf("status %q", s.status)
	}
	if s.bm.chrome.sel == (color.NRGBA{}) || s.lh.p.chrome.sel == (color.NRGBA{}) {
		t.Error("an open panel was never drawn")
	}
	if got := s.toasts.gridBottom - s.mainOrg.Y; got < 150 {
		t.Errorf("editors %d px", got)
	}
}
