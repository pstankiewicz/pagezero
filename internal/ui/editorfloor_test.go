package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"

	"image"
	"pagezero/internal/localhist"
	"pagezero/internal/profiler"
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
	h.size = image.Pt(600, 440)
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
// Bookmarks and Local history are tabs of the one result area (V60B-P8).
func TestCappedPanelsScrollAtSmallSize(t *testing.T) {
	h := stackedPanels(t)
	bm, lh, pad := &h.s.bm, &h.s.lh.p, &h.s.pad
	if lh.vis < 1 || lh.vis >= lhRows {
		t.Fatalf("rows fit: history %d (of %d): expected a shrunk panel", lh.vis, lhRows)
	}
	// The scratchpad, opened first, collapsed to a strip for the result area;
	// expanded again it collapses the result area and its input fits.
	if !h.s.capst.collapsed["pad"] {
		t.Fatalf("scratchpad not collapsed: %v", h.s.capst.collapsed)
	}
	seen := map[int]bool{}
	check := func(name string, sel, top, vis int) {
		t.Helper()
		if sel < top || sel >= top+vis {
			t.Fatalf("%s: row %d selected but rows %d..%d show", name, sel, top, top+vis-1)
		}
		seen[sel] = true
	}
	h.s.showResult(resBookmarks)
	bm.focusReq = true
	h.frame()
	h.frame()
	if bm.vis < 1 || bm.vis >= bmPanelRows {
		t.Fatalf("rows fit: bookmarks %d (of %d): expected a shrunk panel", bm.vis, bmPanelRows)
	}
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

	h.s.showResult(resHistory)
	lh.focusReq = true
	h.frame()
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
	h.size = image.Pt(600, 440)
	h.frame()
	check("history after shrinking", lh.sel, lh.top, lh.vis)
	// Expanding the scratchpad: its input stays inside the panel.
	h.s.capst.raise("pad")
	for range 4 {
		h.frame()
	}
	if pad.rects.input.Empty() || pad.rects.input.Max.Y > pad.rects.out.Max.Y {
		t.Fatalf("scratchpad input %v outside the panel (%v)", pad.rects.input, pad.rects.out)
	}
	if h.s.capst.collapsed["pad"] {
		t.Fatalf("collapsed %v", h.s.capst.collapsed)
	}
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

// With three panels in a short 600x300 window nothing closes silently: the
// older strip collapses to its header so the result area (Bookmarks and
// Local history as tabs, V60B-P8) has room, and it is never drawn at zero
// height or given the keyboard.
func TestStarvedPanelCollapsesInsteadOfClosing(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(600, 300)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	h.s.runCommand(ide.CmdFileLocalHistory)
	for range 6 {
		h.frame()
	}
	s := h.s
	if !s.pad.visible || !s.bm.visible || !s.lh.p.visible {
		t.Fatalf("pad %v bookmarks %v history %v: a panel closed", s.pad.visible, s.bm.visible, s.lh.p.visible)
	}
	if s.status != "" {
		t.Errorf("status %q: nothing should have been closed", s.status)
	}
	if !s.capst.collapsed["pad"] {
		t.Errorf("the scratchpad is not collapsed: %v", s.capst.collapsed)
	}
	if s.lh.p.chrome.sel == (color.NRGBA{}) {
		t.Error("the shown result panel was never drawn")
	}
	// In a short window the floor is half the column.
	if got := s.toasts.gridBottom - s.mainOrg.Y; got < 100 {
		t.Errorf("editors %d px", got)
	}
}

// The collapsed scratchpad expands with a key from the Tab ring; raising the
// result area, which needs room, collapses the scratchpad again.
func TestCollapsedStripExpandsFromKeyboardAndCollapsesTheOther(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(900, 440)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	for range 6 {
		h.frame()
	}
	s := h.s
	if !s.capst.collapsed["pad"] || s.capst.collapsed["results"] {
		t.Fatalf("collapsed %v", s.capst.collapsed)
	}
	st := s.capst.strip("pad")
	h.router.Source().Execute(key.FocusCmd{Tag: &st.tag})
	h.frame()
	if !h.focused(&st.tag) {
		t.Fatal("the collapsed strip is not in the focus ring")
	}
	h.press(key.NameReturn, 0)
	for range 4 {
		h.frame()
	}
	if s.capst.collapsed["pad"] {
		t.Error("Enter did not expand the strip")
	}
	if !s.pad.visible || !s.bm.visible || s.status != "" {
		t.Errorf("a panel closed: pad %v bm %v status %q", s.pad.visible, s.bm.visible, s.status)
	}
	if got := s.toasts.gridBottom - s.mainOrg.Y; got < 150 {
		t.Errorf("editors %d px", got)
	}
	// Opening a result tab by its command expands the area again.
	s.capst.collapse("results", 300)
	s.runCommand(ide.CmdViewBookmarks)
	if s.capst.collapsed["results"] || !s.bm.focusReq {
		t.Errorf("the command did not expand the area: collapsed %v focusReq %v", s.capst.collapsed, s.bm.focusReq)
	}
	for range 4 {
		h.frame()
	}
	if s.capst.collapsed["results"] || !s.capst.collapsed["pad"] {
		t.Errorf("collapsed %v", s.capst.collapsed)
	}
	// Space expands too.
	st = s.capst.strip("pad")
	h.router.Source().Execute(key.FocusCmd{Tag: &st.tag})
	h.frame()
	h.press(key.NameSpace, 0)
	for range 4 {
		h.frame()
	}
	if s.capst.collapsed["pad"] {
		t.Error("Space did not expand the strip")
	}
}

// A click on the collapsed strip expands it.
func TestCollapsedStripExpandsOnClick(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(900, 440)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	for range 6 {
		h.frame()
	}
	s := h.s
	if !s.capst.collapsed["pad"] {
		t.Fatalf("collapsed %v", s.capst.collapsed)
	}
	h.clickSem(semantic.Button, "Expand Scratchpad")
	for range 4 {
		h.frame()
	}
	if s.capst.collapsed["pad"] {
		t.Error("a click did not expand the strip")
	}
}

// A tall window collapses nothing, and the result tabs of the open panels
// stay as they were.
func TestNoCollapseWhenThereIsRoom(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(1440, 900)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	for range 6 {
		h.frame()
	}
	if len(h.s.capst.collapsed) != 0 {
		t.Errorf("collapsed %v in a tall window", h.s.capst.collapsed)
	}
}

// With the same three panels in a 600x600 window nothing closes: Bookmarks
// and Local history share one area instead of stacking (V60B-P8).
func TestResultTabsLeaveRoomForScratchpad(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(600, 600)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	h.s.runCommand(ide.CmdFileLocalHistory)
	for range 4 {
		h.frame()
	}
	s := h.s
	if !s.pad.visible || !s.bm.visible || !s.lh.p.visible || s.status != "" {
		t.Fatalf("pad %v bookmarks %v history %v status %q", s.pad.visible, s.bm.visible, s.lh.p.visible, s.status)
	}
	if got := s.toasts.gridBottom - s.mainOrg.Y; got < 150 {
		t.Errorf("editors %d px", got)
	}
}

// The strip's screen-reader name carries the panel's name, in both languages.
func TestCollapsedStripNamesItsPanel(t *testing.T) {
	for lang, want := range map[string]string{"en": "Expand Scratchpad", "pl": "Rozwiń Scratchpad"} {
		h := bmProject(t, lang)
		h.size = image.Pt(900, 440)
		h.s.runCommand(ide.CmdViewScratchpad)
		h.s.runCommand(ide.CmdViewBookmarks)
		for range 6 {
			h.frame()
		}
		want = h.s.tr.TF("btn_expand_panel", map[string]any{"Name": h.s.tr.T("panel_name_scratchpad")})
		if _, ok := h.find(semantic.Button, want); !ok {
			t.Errorf("%s: no button %q", lang, want)
		}
	}
}

// Expanding a strip gives the keyboard to the panel.
func TestCollapsedStripExpandMovesFocusIntoPanel(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(900, 440)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	for range 6 {
		h.frame()
	}
	st := h.s.capst.strip("pad")
	h.router.Source().Execute(key.FocusCmd{Tag: &st.tag})
	h.frame()
	h.press(key.NameReturn, 0)
	for range 4 {
		h.frame()
	}
	if !h.focused(&h.s.pad.ed) {
		t.Error("the scratchpad input does not have the keyboard after expanding")
	}
}

// A panel the app collapsed because the window was short opens again when
// the window grows enough.
func TestCollapsedPanelReopensWhenWindowGrows(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(900, 440)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	for range 6 {
		h.frame()
	}
	if !h.s.capst.collapsed["pad"] {
		t.Fatalf("collapsed %v", h.s.capst.collapsed)
	}
	h.size = image.Pt(900, 470)
	for range 4 {
		h.frame()
	}
	if !h.s.capst.collapsed["pad"] {
		t.Error("reopened after a small growth")
	}
	h.size = image.Pt(900, 1000)
	for range 6 {
		h.frame()
	}
	if len(h.s.capst.collapsed) != 0 {
		t.Errorf("still collapsed in a tall window: %v", h.s.capst.collapsed)
	}
}

// The command that opens a collapsed panel expands it and asks for focus; it
// does not close the panel.
func TestCommandsExpandCollapsedPanels(t *testing.T) {
	h := bmProject(t, "en")
	s := h.s
	h.frame()
	// Scratchpad.
	s.runCommand(ide.CmdViewScratchpad)
	s.pad.focusReq = false
	s.capst.collapse("pad", 300)
	s.runCommand(ide.CmdViewScratchpad)
	if !s.pad.visible || s.capst.collapsed["pad"] || !s.pad.focusReq {
		t.Errorf("scratchpad: visible %v collapsed %v focusReq %v", s.pad.visible, s.capst.collapsed, s.pad.focusReq)
	}
	s.runCommand(ide.CmdViewScratchpad) // expanded: toggles off
	if s.pad.visible {
		t.Error("scratchpad did not close when expanded")
	}
	// Git: the toggle and a tab.
	s.runCommand(ide.CmdGitToggle)
	for _, show := range []func(){
		func() { s.runCommand(ide.CmdGitToggle) },
		func() { s.showGitTab(gitTabHistory) },
	} {
		s.gp.focusReq = false
		s.capst.collapse("git", 300)
		show()
		if !s.gp.visible || s.capst.collapsed["git"] || !s.gp.focusReq {
			t.Errorf("git: visible %v collapsed %v focusReq %v", s.gp.visible, s.capst.collapsed, s.gp.focusReq)
		}
	}
	// Result tabs whose tab is the active one already.
	s.runCommand(ide.CmdViewBookmarks)
	s.syncResults()
	s.capst.collapse("results", 300)
	s.runCommand(ide.CmdViewBookmarks)
	if s.capst.collapsed["results"] {
		t.Error("Bookmarks left the result area collapsed")
	}
}

// A dock opened by a panel command without a session says so; it does not
// claim kept profiler results.
func TestIdleDockFooterHasNoRetainedText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := bmProject(t, lang)
		s := h.s
		s.runCommand(ide.CmdPanelWatch)
		if s.dbg == nil || !s.dbg.idle {
			t.Fatalf("%s: no idle dock", lang)
		}
		got := s.dbgMessage()
		if got == s.tr.T("dbg_retained") || got == "" || strings.Contains(got, "{key:") {
			t.Errorf("%s: footer %q", lang, got)
		}
	}
}

// idleDockOpen opens the idle dock with a panel command and waits until the
// keyboard is in it.
func idleDockOpen(t *testing.T) *harness {
	t.Helper()
	h := bmProject(t, "en")
	h.s.runCommand(ide.CmdPanelWatch)
	if h.s.dbg == nil || !h.s.dbg.idle {
		t.Fatal("no idle dock")
	}
	h.waitFor("keyboard in the idle dock", func() bool {
		return h.s.dbg != nil && h.router.Source().Focused(&h.s.dbg.tag)
	})
	h.frame()
	h.frame()
	return h
}

// The idle dock stays while it is used: its tabs switch, the pointer moves
// over it and frames pass.
func TestIdleDockStaysWhileUsed(t *testing.T) {
	h := idleDockOpen(t)
	s := h.s
	s.selectTab(tabStack)
	for range 5 {
		h.frame()
	}
	s.selectTab(tabPoints)
	d := s.dbg
	h.router.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(40, float32(h.size.Y-20)), Source: pointer.Mouse})
	for range 5 {
		h.frame()
	}
	if s.dbg != d || !d.idle {
		t.Fatal("the idle dock closed while in use")
	}
}

// Focus moving into the editor closes the idle dock and the editor has it.
func TestIdleDockClosesWhenFocusLeaves(t *testing.T) {
	h := idleDockOpen(t)
	s := h.s
	s.focus = true // what a click into the editor ends in
	h.waitFor("the idle dock closing", func() bool { return s.dbg == nil })
}

func TestIdleDockClosesOnEscape(t *testing.T) {
	h := idleDockOpen(t)
	h.press(key.NameEscape, 0)
	h.waitFor("the idle dock closing", func() bool { return h.s.dbg == nil })
}

// A dock of a session or of kept results is not closed by the focus leaving.
func TestIdleDockCloseSparesOtherDocks(t *testing.T) {
	h := idleDockOpen(t)
	s := h.s
	d := s.dbg
	d.idle = false // a session dock has no idle flag
	d.closeReq = true
	gtx := layout.Context{Ops: &h.ops, Source: h.router.Source()}
	s.idleDockFrame(gtx)
	if s.dbg != d {
		t.Fatal("a dock that is not idle was closed")
	}
	// Kept results keep a dock that has the idle flag too.
	d.idle = true
	s.keep.tl = &profiler.Timeline{}
	s.idleDockFrame(gtx)
	if s.dbg != d {
		t.Fatal("a dock with kept results was closed")
	}
}

// Closing the idle dock releases it and opening a panel again makes a new one.
func TestIdleDockReleasedOnClose(t *testing.T) {
	h := idleDockOpen(t)
	first := h.s.dbg
	h.press(key.NameEscape, 0)
	h.waitFor("close", func() bool { return h.s.dbg == nil })
	h.s.runCommand(ide.CmdPanelWatch)
	if h.s.dbg == nil || h.s.dbg == first || !h.s.dbg.idle {
		t.Fatal("no fresh idle dock after close")
	}
}

// Every focusable part of the idle dock keeps it open when it has the
// keyboard: the splitter (U58-P1) and the Memory panel's fields (R64B-B6).
// Tab from the dock's list gives the keyboard to the editor by design, so the
// parts are focused directly.
func TestIdleDockPartsKeepItOpen(t *testing.T) {
	for _, tab := range []dockTab{tabWatch, tabMemory} {
		h := idleDockOpen(t)
		s := h.s
		s.selectTab(tab)
		h.frame()
		h.frame()
		d := s.dbg
		parts := []struct {
			name string
			tag  any
		}{{"list", &d.tag}, {"splitter", &d.bar.tag}, {"address", &d.addr.ed}, {"memory", &d.me.tag}, {"prompt", &d.prompt.ed}}
		for _, p := range parts {
			name, tag := p.name, p.tag
			h.router.Source().Execute(key.FocusCmd{Tag: tag})
			for range 4 {
				h.frame()
			}
			if !h.focused(tag) {
				if name == "splitter" || name == "list" {
					t.Fatalf("tab %v: the %s did not take the keyboard", tab, name)
				}
				continue // not drawn in this tab
			}
			if s.dbg != d {
				t.Fatalf("tab %v: the idle dock closed with the keyboard in its %s", tab, name)
			}
		}
	}
}

// A panel that a shrinking window collapses while it has the keyboard hands
// the keyboard to its strip, so keys do not vanish (R64B-P1, ux-principles
// 6.2). Enter on the strip expands it again.
func TestCollapseMovesTheKeyboardToTheStrip(t *testing.T) {
	h := bmProject(t, "en")
	h.size = image.Pt(900, 700)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.s.runCommand(ide.CmdViewBookmarks)
	for range 6 {
		h.frame()
	}
	s := h.s
	if !h.focused(&s.bm) {
		t.Fatal("Bookmarks has no keyboard before the shrink")
	}
	h.size = image.Pt(900, 300)
	for range 8 {
		h.frame()
	}
	if !s.capst.collapsed["results"] {
		t.Fatalf("the result area did not collapse: %v", s.capst.collapsed)
	}
	if !h.focused(&s.capst.strip("results").tag) {
		t.Fatalf("the keyboard is not on the strip (bm %v editor %v)", h.focused(&s.bm), h.focused(s.ed))
	}
	h.press(key.NameReturn, 0)
	for range 6 {
		h.frame()
	}
	if s.capst.collapsed["results"] && !s.capst.collapsed["pad"] {
		t.Error("Enter on the strip did not expand the result area")
	}
}

// A panel that the window closes for lack of room gives the keyboard to the
// editor (R64B-P1).
func TestClosedPanelGivesTheKeyboardToTheEditor(t *testing.T) {
	h := bmProject(t, "en")
	s := h.s
	h.size = image.Pt(900, 700)
	s.runCommand(ide.CmdViewBookmarks)
	for range 6 {
		h.frame()
	}
	cp := &cappedPanel{has: func(layout.Context) bool { return true }}
	s.focus = false
	s.keyboardToEditorFrom(layout.Context{}, cp)
	if !s.focus {
		t.Fatal("the editor did not get the keyboard")
	}
	s.focus = false
	s.keyboardToEditorFrom(layout.Context{}, &cappedPanel{has: func(layout.Context) bool { return false }})
	if s.focus {
		t.Fatal("a panel without the keyboard moved it")
	}
}
