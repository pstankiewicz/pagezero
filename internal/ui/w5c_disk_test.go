package ui

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDiskViewHasASeparatorLegend(t *testing.T) {
	root, _ := diskFixture(t)
	h := newHarness(t, root, nil)
	if !h.s.openPath(filepath.Join(root, "game.d64")) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	h.frame()
	got := h.s.tr.T("disk_legend")
	if !strings.Contains(got, "<") || !strings.Contains(got, "del") {
		t.Fatalf("legend %q", got)
	}
}
