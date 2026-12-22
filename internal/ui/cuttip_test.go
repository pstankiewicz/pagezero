package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"pagezero/internal/ide"
)

// hoverLabelled rests the pointer on the centre of the semantic node whose
// label ends with suffix, long enough for a tooltip to show, and returns the
// names of the tooltips drawn. It fails when there is no such node.
func (h *harness) hoverLabelled(suffix string) []string {
	h.t.Helper()
	var at image.Rectangle
	for _, n := range h.semNodes() {
		if n.Desc.Label != "" && strings.HasSuffix(n.Desc.Label, suffix) {
			at = n.Desc.Bounds
		}
	}
	if at.Empty() {
		h.t.Fatalf("no node labelled %q", suffix)
	}
	var names []string
	tipSpy = func(n, _ string) { names = append(names, n) }
	defer func() { tipSpy = nil }()
	pos := f32.Pt(float32(at.Min.X+at.Dx()/2), float32(at.Min.Y+at.Dy()/2))
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos})
	now := time.Now()
	h.frameAt(now)
	h.frameAt(now)
	h.frameAt(now.Add(tipDelay + time.Millisecond))
	return names
}

// The recent list (in the palette) shows the whole path of a row it cuts in a
// tooltip, and gives a row that fits none (B45-P5).
func TestRecentListTooltipOnlyForACutPath(t *testing.T) {
	h := findHarness(t, nil)
	long := "/home/someone/projects/a-rather-long-folder-name/with/many/nested/subfolders/and-a-final-project-folder-name"
	h.s.sess.RecentFolders = []string{long, "/tmp/a"}
	h.s.runCommand(ide.CmdFileOpenRecent)
	h.frame()
	h.frame()
	h.size = image.Pt(600, 700)
	h.frame()
	h.frame()
	if got := h.hoverLabelled(long); len(got) != 1 || got[0] != long {
		t.Errorf("tooltips for the cut path: %q, want the whole path", got)
	}
	if got := h.hoverLabelled("/tmp/a"); len(got) != 0 {
		t.Errorf("a path that fits has a tooltip: %q", got)
	}
}

// A use in the References panel whose text is cut shows it whole in a tooltip.
func TestReferencesPanelTooltipOnlyForACutRow(t *testing.T) {
	h := findHarness(t, nil)
	h.size = image.Pt(600, 700)
	long := "jsr a_very_long_routine_name_that_cannot_fit_in_a_narrow_panel_" + strings.Repeat("and_more_", 12)
	h.s.showRefs("Uses", "main.asm", []palItem{
		{title: long, enabled: true, line: 1, file: "main.asm"},
		{title: "rts", enabled: true, line: 2, file: "main.asm"},
	})
	h.frame()
	h.frame()
	if got := h.hoverLabelled(long); len(got) != 1 || got[0] != long {
		t.Errorf("tooltips for the cut row: %q, want the whole text", got)
	}
	if got := h.hoverLabelled(", rts"); len(got) != 0 {
		t.Errorf("a row that fits has a tooltip: %q", got)
	}
}
