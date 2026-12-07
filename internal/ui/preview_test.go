package ui

import (
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

const previewAsm = "* = $C000\nstart:\n  lda #$00\n  sta $d020\n  inx\n  bne start\n  rts\n"

func previewHarness(t *testing.T) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"main.asm\"]\n",
		"main.asm":      previewAsm,
	})
	h := newHarness(t, root, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	return h
}

// previewRowPos is the window position of a click in row k of the panel,
// at x pixels from the panel's left edge.
func previewRowPos(h *harness, k, x int) f32.Point {
	p := &h.s.prev
	top := h.size.Y - 24 - (p.headerH + previewRows*p.rowH)
	return f32.Pt(float32(h.s.mainOrg.X+x), float32(top+p.headerH+k*p.rowH+p.rowH/2))
}

func previewClick(h *harness, pos f32.Point) {
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: pos})
	h.frame()
	h.frame()
}

func TestPreviewPanelHiddenDoesNothing(t *testing.T) {
	h := previewHarness(t)
	h.frame()
	if h.s.prev.svc != nil || h.s.prev.visible {
		t.Fatal("the preview exists before it was asked for")
	}
}

func TestPreviewPanelShowsRowsAndSyncsLines(t *testing.T) {
	h := previewHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.waitFor("listing", func() bool { return h.s.prev.listing() != nil })
	l := h.s.prev.listing()
	if len(l.Rows) != 5 || l.Rows[0].Text != "LDA #$00" || l.Rows[0].Addr != 0xC000 {
		t.Fatalf("rows: %+v", l.Rows)
	}
	h.frame()
	h.frame()

	// The caret line is highlighted: put the caret on "inx" (line 5).
	h.s.ed.SetCaret(h.s.doc.Buf.LineStart(4))
	h.frame()
	sum, ok := h.s.previewSum(l)
	if !ok || sum.MinCycles != 2 || sum.Bytes != 1 {
		t.Fatalf("sum of the caret line: %+v ok=%v", sum, ok)
	}
	if h.s.prev.top > 2 {
		t.Errorf("rows not scrolled to the caret: top=%d", h.s.prev.top)
	}

	// Clicking the text of row 3 (bne) moves the caret to its line.
	previewClick(h, previewRowPos(h, 3, 300))
	if line, _ := h.s.ed.Caret(); line != 5 {
		t.Fatalf("caret on line %d (0-based), want 5", line)
	}
	if h.s.prev.selA != 3 {
		t.Errorf("row not selected: %d", h.s.prev.selA)
	}

	// Clicking the address of row 1 toggles a breakpoint on the address of
	// its instruction ($C002), not on its source line.
	previewClick(h, previewRowPos(h, 1, 20))
	if _, ok := h.s.ctl.Breakpoints.GetAddr(0xC002); !ok {
		t.Fatalf("no breakpoint on $C002: %+v", h.s.ctl.Breakpoints.List())
	}
	if _, ok := h.s.ctl.Breakpoints.Get("main.asm", 4); ok {
		t.Fatal("a breakpoint on the source line")
	}
	previewClick(h, previewRowPos(h, 1, 20))
	if h.s.ctl.Breakpoints.Len() != 0 {
		t.Error("the second click did not remove the breakpoint")
	}

	// Hiding the panel stops the service and drops the listing.
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	if h.s.prev.svc.Visible() || h.s.prev.listing() != nil {
		t.Error("the preview is still alive after hiding")
	}
}

func TestPreviewRebuildsAfterEdit(t *testing.T) {
	h := previewHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.waitFor("listing", func() bool { return h.s.prev.listing() != nil })
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.typeText("  nop\n")
	h.waitFor("rebuilt listing", func() bool {
		l := h.s.prev.listing()
		return l != nil && len(l.Rows) == 6
	})
}

func TestPreviewStringsInBothLanguages(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"cmd_preview_toggle", "preview_title", "preview_none", "preview_unsupported",
			"preview_building", "preview_sum", "preview_sum_bytes", "preview_raster", "preview_iter"} {
			if v := tr.T(k); v == "" || v == k || strings.Contains(v, "missing") {
				t.Errorf("%s: key %s gives %q", lang, k, v)
			}
		}
	}
}
