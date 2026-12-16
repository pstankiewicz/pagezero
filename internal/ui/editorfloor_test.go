package ui

import (
	"image"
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
		if !h.s.pad.visible || !h.s.bm.visible || !h.s.lh.p.visible {
			t.Fatalf("%v: panels pad %v bm %v lh %v", size, h.s.pad.visible, h.s.bm.visible, h.s.lh.p.visible)
		}
		got := h.s.toasts.gridBottom - h.s.mainOrg.Y
		if min := 150; got < min {
			t.Errorf("%v: the editors are %d px high, want at least %d", size, got, min)
		}
	}
}
