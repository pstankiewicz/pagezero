package ui

import (
	"errors"
	"testing"

	"gioui.org/f32"

	"pagezero/internal/ide"
	"pagezero/internal/preview"
)

func previewCHarness(t *testing.T) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"oscar64\"\nsources = [\"main.c\"]\n",
		"main.c":        "int main(void) {\n    return 0;\n}\n",
	})
	h := newHarness(t, root, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	return h
}

// previewBtnPos is the window position of a header button of the panel.
func previewBtnPos(t *testing.T, h *harness, id int) f32.Point {
	t.Helper()
	p := &h.s.prev
	top := h.size.Y - 24 - (p.headerH + previewRows*p.rowH)
	for _, b := range p.btns {
		if b.id == id {
			return f32.Pt(float32(h.s.mainOrg.X+(b.x0+b.x1)/2), float32(top+p.rowH/2))
		}
	}
	t.Fatalf("no button %d in %+v", id, p.btns)
	return f32.Point{}
}

func TestPreviewCRunsOnDemandOnly(t *testing.T) {
	h := previewCHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	p := &h.s.prev
	if !p.waiting || p.have {
		t.Fatalf("a compiler ran without a request: waiting=%v have=%v", p.waiting, p.have)
	}
	if got, _ := h.s.previewStatus(); got != h.s.tr.T("preview_press_refresh") {
		t.Errorf("status %q", got)
	}
	// Edits do not start it either.
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.typeText("\n")
	if !p.waiting || p.have {
		t.Fatal("an edit started a compiler")
	}

	// Refresh asks for it. The compiler of the target is oscar64: where it is
	// not installed the outcome says so (the test does not depend on it).
	previewClick(h, previewBtnPos(t, h, btnRefresh))
	h.waitFor("outcome", func() bool { return p.have })
	if p.out.Provider != "c" {
		t.Fatalf("outcome: %+v", p.out)
	}
	if errors.Is(p.out.Err, preview.ErrNoTool) {
		if got, _ := h.s.previewStatus(); got != h.s.tr.TF("preview_no_tool", map[string]any{"Tool": "oscar64"}) {
			t.Errorf("status %q", got)
		}
	}
	if p.waiting || p.stale {
		t.Errorf("waiting=%v stale=%v", p.waiting, p.stale)
	}
	// An edit after the build marks the listing as old and builds nothing.
	h.typeText("\n")
	if !p.stale {
		t.Error("the listing is not marked as stale")
	}
}

func TestPreviewRasterModeToggle(t *testing.T) {
	h := previewHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.waitFor("listing", func() bool { return h.s.prev.listing() != nil })
	h.frame()
	p := &h.s.prev
	if p.noBadlines {
		t.Fatal("badlines are off by default")
	}
	previewClick(h, previewBtnPos(t, h, btnBadlines))
	if !p.noBadlines {
		t.Fatal("the button did not switch the mode")
	}
	previewClick(h, previewBtnPos(t, h, btnBadlines))
	if p.noBadlines {
		t.Fatal("the button did not switch back")
	}
}

func TestPreviewCompareOnlyForC(t *testing.T) {
	h := previewHarness(t) // an assembler file
	h.s.disp.Do(ide.CmdTogglePreview)
	h.waitFor("listing", func() bool { return h.s.prev.listing() != nil })
	h.frame()
	for _, b := range h.s.prev.btns {
		if b.id == btnCompare || b.id == btnRefresh {
			t.Errorf("button %d on an assembler file", b.id)
		}
	}
	h.s.previewToggleCompare()
	if h.s.prev.cmp {
		t.Error("compare turned on for a non-C file")
	}
}

func TestPreviewCompareShowsTable(t *testing.T) {
	h := previewCHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	p := &h.s.prev
	previewClick(h, previewBtnPos(t, h, btnCompare))
	if !p.cmp {
		t.Fatal("compare did not turn on")
	}
	// The three compilers are asked; which of them are installed here is not
	// the test's business.
	h.waitFor("table", func() bool { return p.cmpHave })
	if tab := p.cmpOut.Table; len(tab.Kinds) != 3 {
		t.Fatalf("table: %+v", tab)
	}
	h.frame()
	h.frame()
	// Leaving the table goes back to the listing.
	previewClick(h, previewBtnPos(t, h, btnCompare))
	if p.cmp || p.cmpHave {
		t.Error("compare did not turn off")
	}
}
