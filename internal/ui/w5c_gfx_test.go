package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func TestD018HelperOfACharsetEditor(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" && h.s.ws.Project != nil })
	if h.s.cmdEnabled(ide.CmdGfxD018) {
		t.Fatal("enabled without a charset editor")
	}
	h.s.disp.Do(ide.CmdGfxNew)
	h.s.gfx.ask.ed.SetText("assets/font")
	answer(t, h, "charset")
	if !h.s.cmdEnabled(ide.CmdGfxD018) {
		t.Fatal("disabled in a charset editor")
	}
	h.s.disp.Do(ide.CmdGfxD018)
	h.s.gfx.ask.submit("$2000 $0400")
	if !strings.Contains(h.s.status, "$D018 = $18") || !strings.Contains(h.s.status, "bank 0") {
		t.Fatalf("status %q", h.s.status)
	}
	h.s.disp.Do(ide.CmdGfxD018)
	h.s.gfx.ask.submit("$2000 $4400")
	if strings.Contains(h.s.status, "$D018 =") {
		t.Fatalf("two banks accepted: %q", h.s.status)
	}
}
