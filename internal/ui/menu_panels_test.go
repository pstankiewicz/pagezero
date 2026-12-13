package ui

import (
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// The Panels submenu names panels as the dock's tabs do (no "Debug Panel:"
// prefix, the palette keeps it), and Continue is in the Debug menu once.
func TestDebugMenuPanelNamesAndContinue(t *testing.T) {
	h := newHarness(t, "", nil)
	var dbg menuTop
	for _, top := range h.s.menu.tops {
		if top.title == h.s.tr.T("menu_debug") {
			dbg = top
		}
	}
	items := dbg.items()
	seen := map[string]int{}
	for _, it := range items {
		if it.cmd != "" {
			seen[h.s.itemTitle(it)]++
		}
	}
	for title, n := range seen {
		if n > 1 {
			t.Errorf("%q is in the Debug menu %d times", title, n)
		}
	}
	var panels []menuItem
	for _, it := range items {
		if it.label == h.s.tr.T("menu_debug_panels") {
			panels = it.sub()
		}
	}
	if len(panels) == 0 {
		t.Fatal("no Panels submenu")
	}
	for _, it := range panels {
		if it.sep {
			continue
		}
		if title := h.s.itemTitle(it); strings.Contains(title, "Debug Panel") {
			t.Errorf("row %q keeps the prefix", title)
		}
	}
	if got := h.s.itemTitle(menuItem{cmd: ide.CmdPanelRegs}); got != h.s.panelName(tabRegs) {
		t.Errorf("registers row %q", got)
	}
	if got := h.s.cmdTitle(ide.CmdPanelRegs); !strings.Contains(got, "Debug Panel") {
		t.Errorf("the palette title lost its category: %q", got)
	}
}
