package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// resultsRig opens Bookmarks and Local history on one project: two result
// panels at once.
func resultsRig(t *testing.T, size image.Point) *harness {
	t.Helper()
	h := lhProject(t, "en")
	h.size = size
	h.lhSave("one\nlda #2\nrts\n")
	h.atLine(2)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.s.runCommand(ide.CmdViewBookmarks)
	h.frame()
	h.s.runCommand(ide.CmdFileLocalHistory)
	h.frame()
	h.frame()
	return h
}

// tabAt is the window position of the middle of a result tab's name.
func (h *harness) tabAt(k resultKind) image.Point {
	r := h.s.res.rects[k]
	return h.s.stackAt(h.s.res.yOff, image.Pt(r.Min.X+r.Dx()/3, r.Min.Y+r.Dy()/2))
}

// V60B-P8: two result panels share one area with a tab each; the newer one
// is shown and the editor keeps its room.
func TestResultPanelsShareOneTabbedArea(t *testing.T) {
	h := resultsRig(t, image.Pt(900, 600))
	s := h.s
	if !s.bm.visible || !s.lh.p.visible {
		t.Fatalf("bookmarks %v history %v: both stay open", s.bm.visible, s.lh.p.visible)
	}
	if len(s.res.order) != 2 || s.res.active != resHistory || s.res.tabH == 0 {
		t.Fatalf("order %v active %v tabH %d", s.res.order, s.res.active, s.res.tabH)
	}
	if strings.Contains(s.status, "Not enough room") {
		t.Errorf("status %q", s.status)
	}
	if !h.focused(&s.lh.p) {
		t.Error("the newly opened panel does not have the keyboard")
	}
	// A click on the Bookmarks tab shows it and gives it the keyboard.
	at := h.tabAt(resBookmarks)
	h.click(at.X, at.Y)
	h.frame()
	if s.res.active != resBookmarks || !h.focused(&s.bm) {
		t.Fatalf("after the click: active %v, bookmarks focused %v", s.res.active, h.focused(&s.bm))
	}
	// The show command of a background tab brings it to the front.
	s.runCommand(ide.CmdFileLocalHistory)
	h.frame()
	h.frame()
	if s.res.active != resHistory {
		t.Fatalf("Local History command: active %v", s.res.active)
	}
}

// The tab order keys step through the result tabs while the keyboard is in
// the area; Escape closes the shown tab only.
func TestResultTabsKeys(t *testing.T) {
	h := resultsRig(t, image.Pt(1440, 900))
	s := h.s
	bs := s.keymap.Keys(ide.CmdTabOrderNext)
	if len(bs) == 0 {
		t.Fatal("no key for the next tab")
	}
	h.press(bs[0].Name, bs[0].Modifiers)
	if s.res.active != resBookmarks || !h.focused(&s.bm) {
		t.Fatalf("next tab: active %v, bookmarks focused %v", s.res.active, h.focused(&s.bm))
	}
	h.press(bs[0].Name, bs[0].Modifiers)
	if s.res.active != resHistory || !h.focused(&s.lh.p) {
		t.Fatalf("next tab wraps: active %v", s.res.active)
	}
	h.press(key.NameEscape, 0)
	h.frame()
	if s.lh.p.visible || !s.bm.visible || s.res.active != resBookmarks || s.res.tabH != 0 {
		t.Fatalf("Escape: history %v bookmarks %v active %v tabH %d", s.lh.p.visible, s.bm.visible, s.res.active, s.res.tabH)
	}
}

// The close button of a tab closes that panel, not the shown one.
func TestResultTabClose(t *testing.T) {
	h := resultsRig(t, image.Pt(900, 600))
	s := h.s
	r := s.res.rects[resBookmarks]
	at := s.stackAt(s.res.yOff, image.Pt(r.Max.X-r.Dy()/2, r.Min.Y+r.Dy()/2))
	h.click(at.X, at.Y)
	h.frame()
	h.frame()
	if s.bm.visible || !s.lh.p.visible || s.res.active != resHistory {
		t.Fatalf("close X: bookmarks %v history %v active %v", s.bm.visible, s.lh.p.visible, s.res.active)
	}
}

// All four result panels open at once: one area, the editor keeps its floor
// and nothing is closed to make room.
func TestFourResultPanelsKeepEditor(t *testing.T) {
	h := resultsRig(t, image.Pt(900, 600))
	s := h.s
	s.showRefs("References to start (1)", s.doc.Path, []palItem{{title: "lda #2", line: 1}})
	h.frame()
	s.runCommand(ide.CmdEditFindInFiles)
	h.frame()
	h.frame()
	if len(s.res.order) != 4 || s.res.active != resFind {
		t.Fatalf("order %v active %v", s.res.order, s.res.active)
	}
	if !s.refs.visible || !s.bm.visible || !s.lh.p.visible || !s.fb.open {
		t.Fatal("a result panel was closed")
	}
	if strings.Contains(s.status, "Not enough room") {
		t.Errorf("status %q", s.status)
	}
	if top := s.stackTop - s.mainOrg.Y; top < 150 {
		t.Errorf("the editor keeps %d px", top)
	}
	for _, k := range []resultKind{resFind, resRefs, resBookmarks, resHistory} {
		if s.res.rects[k].Empty() {
			t.Errorf("tab %v not drawn", k)
		}
	}
}

func (h *harness) focused(tag any) bool { return h.router.Source().Focused(tag) }

// Stepping through the uses of References from the editor brings its tab to
// the front, so the selected use is in view (ux-principles 3.4).
func TestStepRefShowsReferencesTab(t *testing.T) {
	h := resultsRig(t, image.Pt(900, 600))
	s := h.s
	s.showRefs("References to start (2)", s.doc.Path, []palItem{{title: "one", line: 0}, {title: "lda #2", line: 1}})
	h.frame()
	s.showResult(resBookmarks)
	h.frame()
	if s.res.active != resBookmarks {
		t.Fatalf("active %v", s.res.active)
	}
	s.stepRef(1)
	h.frame()
	if s.res.active != resRefs {
		t.Fatalf("after stepping a use: active %v", s.res.active)
	}
}
