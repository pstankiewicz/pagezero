package ui

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/ide"
	"pagezero/internal/preview"
)

// sharedHarness shows the gutter columns and the 6502 panel of previewAsm,
// both with short debounce times, and waits for their first results.
func sharedHarness(t *testing.T) *harness {
	t.Helper()
	h := previewHarness(t)
	if !h.s.asmInfo {
		h.s.setAsmInfo(true, false)
	}
	h.s.gut.SetDebounce(5 * time.Millisecond)
	h.s.disp.Do(ide.CmdTogglePreview)
	p := &h.s.prev
	p.svc.SetVisible(false)
	p.svc = preview.NewService(preview.Config{Providers: preview.BuiltinShared(h.s.asmShare), Debounce: 20 * time.Millisecond, Wake: h.s.wake})
	p.svc.SetVisible(true)
	p.seenDoc = nil
	waitBoth(h, 0)
	return h
}

// waitBoth waits until the gutter and the 6502 panel both show the program
// with n more "inx" lines in front of the "rts": the rts is then on the
// 0-based line 6+n at $C008+n.
func waitBoth(h *harness, n int) {
	h.t.Helper()
	addr := 0xC008 + n
	h.waitFor("the gutter and the panel of the new text", func() bool {
		c := h.s.gut.Latest().Cell("main.asm", 6+n)
		l := h.s.prev.listing()
		return c.OK && c.Addr == addr && l != nil && len(l.Rows) == 5+n && l.Rows[len(l.Rows)-1].Addr == addr
	})
}

// typeInx puts the caret at the start of the rts line and types a line.
func typeInx(h *harness, n int) {
	h.s.ed.SetCaret(h.s.doc.Buf.LineStart(6 + n))
	h.router.Queue(key.EditEvent{Text: "  inx\n"})
	h.frame()
}

// With the gutter and the 6502 panel both on, an edit is assembled once:
// the second of them takes the result of the first.
func TestGutterAndPreviewAssembleOncePerVersion(t *testing.T) {
	h := sharedHarness(t)
	sh := h.s.asmShare
	for n := 1; n <= 4; n++ {
		runs, reused := sh.Runs(), sh.Reused()
		typeInx(h, n-1)
		waitBoth(h, n)
		// Let a late second job show itself.
		for range 5 {
			h.frame()
			time.Sleep(5 * time.Millisecond)
		}
		if got := sh.Runs() - runs; got != 1 {
			t.Fatalf("edit %d: %d assemblies, want 1", n, got)
		}
		if sh.Reused() == reused {
			t.Fatalf("edit %d: no caller took the shared result", n)
		}
	}
}

// Rapid typing: the panel's builds are cancelled and the gutter's jobs
// replaced while keys come; what both show at the end is the last text,
// never an older version's result.
func TestSharedAssemblyRapidTypingShowsLastText(t *testing.T) {
	h := sharedHarness(t)
	const keys = 30
	for n := range keys {
		typeInx(h, n)
	}
	waitBoth(h, keys)
	t.Logf("%d versions: %d assemblies, %d shared", keys, h.s.asmShare.Runs(), h.s.asmShare.Reused())
}

// With only one of them on, it assembles alone, as before.
func TestGutterAloneAssembles(t *testing.T) {
	h := previewHarness(t)
	if !h.s.asmInfo {
		h.s.setAsmInfo(true, false)
	}
	h.s.gut.SetDebounce(5 * time.Millisecond)
	h.waitFor("the gutter", func() bool { return h.s.gut.Latest().Cell("main.asm", 6).OK })
	runs := h.s.asmShare.Runs()
	typeInx(h, 0)
	h.waitFor("the gutter of the new text", func() bool {
		c := h.s.gut.Latest().Cell("main.asm", 7)
		return c.OK && c.Addr == 0xC009
	})
	if got := h.s.asmShare.Runs() - runs; got != 1 {
		t.Fatalf("%d assemblies, want 1", got)
	}
}
