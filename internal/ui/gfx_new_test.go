package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
)

func TestNewGraphicsMakesFilesOfEachKind(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" && h.s.ws.Project != nil })
	for _, c := range []struct {
		button, file string
		check        func(any) bool
	}{
		{"sprites x8", "assets/n1.spd", func(m any) bool { s, ok := m.(*gfx.SpriteSet); return ok && s.Len() == 8 }},
		{"charset mc", "assets/n2.bin", func(m any) bool { c, ok := m.(*gfx.Charset); return ok && c.Multi() }},
		{"bitmap mc", "assets/n3.koa", func(m any) bool { b, ok := m.(*gfx.Bitmap); return ok && b.Multi() }},
		{"text screen", "assets/n4.bin", func(m any) bool { _, ok := m.(*gfx.TextScreen); return ok }},
	} {
		h.s.disp.Do(ide.CmdGfxNew)
		h.s.gfx.ask.ed.SetText(strings.TrimSuffix(c.file, filepath.Ext(c.file)))
		answer(t, h, c.button)
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(c.file))); err != nil {
			t.Fatalf("%s: %v (%q)", c.button, err, h.s.status)
		}
		if ed := h.s.curGfx().ed; !c.check(ed.Model()) || ed.File.Path == "" || ed.Modified() {
			t.Fatalf("%s: wrong editor", c.button)
		}
	}
}

func TestNewGraphicsNeverOverwritesAndStaysInTheProject(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n", "assets/hero.spd": "keep"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" && h.s.ws.Project != nil })
	h.s.newGfx("assets/hero", h.s.gfxNewKinds()[0])
	if b, _ := os.ReadFile(filepath.Join(root, "assets", "hero.spd")); string(b) != "keep" {
		t.Fatal("overwritten")
	}
	if _, err := os.Stat(filepath.Join(root, "assets", "hero-2.spd")); err != nil {
		t.Fatalf("no numbered file: %v", err)
	}
	h.s.newGfx("../../escape", h.s.gfxNewKinds()[0])
	if _, err := os.Stat(filepath.Join(root, "..", "..", "escape.spd")); err == nil {
		t.Fatal("escaped the project")
	}
}

func TestInsertBinaryLineOfTheLastExport(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": musicToml, "src/main.asm": "nop\n", "gfx/level.bin": "x"})
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.disp.Do(ide.CmdGfxInsertBinary)
	if h.s.status != h.s.tr.T("gfx_bin_none") {
		t.Fatalf("status %q", h.s.status)
	}
	h.s.gfxExported(filepath.Join(root, "gfx", "level.bin"))
	h.s.disp.Do(ide.CmdGfxInsertBinary)
	if got := string(h.s.doc.Buf.Bytes()); !strings.Contains(got, `.binary "../gfx/level.bin"`) {
		t.Fatalf("%q (%q)", got, h.s.status)
	}
	h.s.gfxExported(filepath.Join(t.TempDir(), "out.bin"))
	h.s.disp.Do(ide.CmdGfxInsertBinary)
	if h.s.status != h.s.tr.T("gfx_bin_outside") {
		t.Fatalf("status %q", h.s.status)
	}
}

func TestProjectCommandsAreOffWithoutProject(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	h := newHarness(t, "", nil)
	for _, c := range []ide.Command{ide.CmdGfxNew, ide.CmdGfxInsertBinary, ide.CmdSIDAddToProject} {
		on, why := h.s.cmdState(c)
		if on || why != whyProject {
			t.Fatalf("%s: on %v why %q", c, on, why)
		}
		if h.s.cmdDisabledReason(c) != h.s.tr.T("palette_why_project") {
			t.Fatalf("%s: reason %q", c, h.s.cmdDisabledReason(c))
		}
		h.s.runCommand(c)
	}
	// Even called directly nothing is written.
	h.s.askNewGfx()
	if h.s.gfx.ask != nil {
		t.Fatal("asked for a name without a project")
	}
	h.s.newGfx("assets/new", h.s.gfxNewKinds()[0])
	if h.s.status != h.s.tr.T("gfx_new_noproject") {
		t.Fatalf("status %q", h.s.status)
	}
	if ents, _ := os.ReadDir(cwd); len(ents) != 0 {
		t.Fatalf("files written outside a project: %v", ents)
	}
}
