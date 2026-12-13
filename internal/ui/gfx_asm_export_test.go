package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func TestExportTextScreenAsAssemblyInclude(t *testing.T) {
	h := musicRig(t, nil) // the target builds with 64tass
	root := h.s.ws.Project.Root
	if h.s.cmdEnabled(ide.CmdGfxExportAsm) {
		t.Fatal("enabled without a graphics tab")
	}
	h.s.newGfx("assets/title", h.s.gfxNewKinds()[len(h.s.gfxNewKinds())-1])
	g := h.s.curGfx()
	if g == nil || !h.s.cmdEnabled(ide.CmdGfxExportAsm) {
		t.Fatalf("no text screen; status %q", h.s.status)
	}
	h.s.disp.Do(ide.CmdGfxExportAsm)
	if got := h.s.gfx.ask.ed.Text(); got != "assets/title.inc" {
		t.Fatalf("strip prefill %q", got)
	}
	h.s.gfx.ask.submit("out/title.inc")
	b, err := os.ReadFile(filepath.Join(root, "out", "title.inc"))
	if err != nil {
		t.Fatalf("%v (%q)", err, h.s.status)
	}
	txt := string(b)
	for _, w := range []string{"title_mode = 0", "title_screen\n", "title_colour\n", "        .byte $"} {
		if !strings.Contains(txt, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Contains(txt, "!byte") {
		t.Error("the project builds with 64tass: no ACME directive expected")
	}
	// Only a text screen is exported.
	h.s.disp.Do(ide.CmdGfxNewTiles)
	h.s.gfx.ask.submit("2x2 5x3")
	if h.s.cmdEnabled(ide.CmdGfxExportAsm) {
		t.Fatal("enabled for tiles")
	}
	h.s.askExportAsm()
	if h.s.status != h.s.tr.T("gfx_asm_only_screen") {
		t.Fatalf("status %q", h.s.status)
	}
}
