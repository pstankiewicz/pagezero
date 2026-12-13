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

func TestToolDialogRemembersItsFields(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.openTool("table")
	f := h.s.td.fields
	f[0].idx = 1
	f[2].ed.SetText("64")
	h.s.closeTool()
	h.s.openTool("table")
	f = h.s.td.fields
	if f[0].idx != 1 || f[2].value() != "64" {
		t.Fatalf("not remembered: kind %d size %q", f[0].idx, f[2].value())
	}
	// Another kind of dialog is not touched.
	h.s.closeTool()
	h.s.openTool("gradient")
	if h.s.td.fields[0].value() != "blue" {
		t.Fatalf("gradient %q", h.s.td.fields[0].value())
	}
}
