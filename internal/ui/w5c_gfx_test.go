package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/project"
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

func TestHexAnswerCanBeChangedFromTheHexTab(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n", "data.bin": strings.Repeat("\x00", 2048)})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" && h.s.ws.Project != nil })
	path := filepath.Join(root, "data.bin")
	h.s.openGfxFile(path)
	answer(t, h, "hex")
	bt := h.s.fgroup().cur().bt
	if bt == nil || !h.s.binHexAnswered(bt) {
		t.Fatal("no hex tab with a remembered answer")
	}
	h.s.openGfxFile(path)
	if h.s.gfx.ask != nil && len(h.s.gfx.ask.buttons) > 0 && h.s.fgroup().cur().bt == nil {
		t.Fatal("asked again although the answer is remembered")
	}
	h.s.binChangeType(bt)
	if h.s.gfxKinds[h.s.gfxKindKey(path)] != "" {
		t.Fatal("answer kept")
	}
	answer(t, h, "charset")
	if h.s.curGfx() == nil || h.s.binHexAnswered(bt) {
		t.Fatalf("not a charset editor; status %q", h.s.status)
	}
}

func TestOpenGraphicsFileHasABrowseButton(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" && h.s.ws.Project != nil })
	picked := filepath.Join(root, "x.spd")
	h.s.dlg.chooseFile = func() (string, error) { return picked, nil }
	h.s.disp.Do(ide.CmdGfxOpen)
	if h.s.gfx.ask == nil || !h.s.gfx.ask.hasText {
		t.Fatal("no path strip")
	}
	answer(t, h, "browse")
	h.waitFor("the chosen file is tried", func() bool { return strings.Contains(h.s.status, "x.spd") })
}

func TestTileExportOfAnUnsavedProjectSavesFirst(t *testing.T) {
	h := musicRig(t, nil)
	h.s.disp.Do(ide.CmdGfxNewTiles)
	answer(t, h, "2x2")
	if h.s.curGfx().ed.File.Path != "" {
		t.Fatal("a new project has a file")
	}
	h.s.disp.Do(ide.CmdGfxExportBins)
	a := h.s.gfx.ask
	if a == nil || !a.hasText || !strings.Contains(a.label, s0(h, "gfx_save_as_prompt")) {
		t.Fatalf("no Save As question: %+v", a)
	}
	a.submit("gfx/level.ctm")
	if h.s.curGfx().ed.File.Path == "" {
		t.Fatalf("not saved; status %q", h.s.status)
	}
	// The export dialog follows, with the include of the project's assembler.
	a = h.s.gfx.ask
	if a == nil {
		t.Fatal("no export dialog after saving")
	}
	found := false
	for _, b := range a.buttons {
		if strings.Contains(b.label, "64tass") {
			found = true
		}
	}
	if !found {
		t.Fatalf("Include does not default to 64tass: %v", a.buttons)
	}
}

func s0(h *harness, key string) string { return h.s.tr.T(key) }

func TestTileIncludeFollowsTheTargets(t *testing.T) {
	for asm, want := range map[string]string{"": "acme", "auto": "acme", "kickass": "kickass", "zpasm-64tass": "64tass", "ca65": "ca65", "dasm": "dasm"} {
		p := &project.Project{Targets: []project.Target{{Assembler: asm}}}
		if got := tileInclude(p); got != want {
			t.Errorf("%q: %q, want %q", asm, got, want)
		}
	}
	if got := tileInclude(&project.Project{Targets: []project.Target{{Language: project.LangC}}}); got != "c" {
		t.Errorf("C target: %q", got)
	}
}
