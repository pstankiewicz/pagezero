package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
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

func gfxExportWindow(t *testing.T) (*harness, string) {
	t.Helper()
	root := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil && h.s.doc.Path != "" })
	return h, root
}

func TestGfxExportsPrefillAndOfferInsert(t *testing.T) {
	h, root := gfxExportWindow(t)
	s := h.s
	s.newGfx("assets/hero", s.gfxNewKinds()[0]) // 8 sprites, hero.spd, shown
	if s.curGfx() == nil {
		t.Fatal("no graphics tab")
	}
	s.gfx.lastExport = ""
	s.disp.Do(ide.CmdGfxExportPRG)
	if got := s.gfx.ask.ed.Text(); got != "build/hero.prg" {
		t.Fatalf("PRG strip %q", got)
	}
	s.gfx.ask.submit("build/hero.prg")
	want := filepath.Join(root, "build", "hero.prg")
	if s.gfx.lastExport != want {
		t.Fatalf("lastExport %q, status %q", s.gfx.lastExport, s.status)
	}
	// Pointers.
	s.gfx.lastExport = ""
	s.disp.Do(ide.CmdGfxExportPointers)
	h.frame()
	if s.td == nil || s.td.kind != "sprptr" {
		t.Fatal("no pointers dialog")
	}
	s.td.fields[5].ed.SetText(s.gfxStrip(s.curGfx(), "build", "_pointers.s"))
	h.frame()
	s.toolInsert()
	if s.gfx.lastExport != filepath.Join(root, "build", "hero_pointers.s") {
		t.Fatalf("pointers: lastExport %q (%q)", s.gfx.lastExport, s.status)
	}
	// PNG gets the folder and the stem, but no Insert offer.
	s.gfx.lastExport = ""
	s.closeAsk()
	s.showGfx(s.gfx.tabs[0]) // Insert showed the code it wrote to
	s.disp.Do(ide.CmdGfxExportPNG)
	if got := s.gfx.ask.ed.Text(); got != "build/hero.png" {
		t.Fatalf("PNG strip %q", got)
	}
	s.closeAsk()
	// A Save of the asset remembers it, too.
	s.saveGfx(s.curGfx())
	if s.gfx.lastExport != filepath.Join(root, "assets", "hero.spd") {
		t.Fatalf("save: lastExport %q", s.gfx.lastExport)
	}
}

func TestGfxSaveAsPrefillAndInsertShowsTheSource(t *testing.T) {
	h, root := gfxExportWindow(t)
	s := h.s
	main := s.cur
	ed, err := gfxed.NewEditor(s.tr, gfx.NewSpriteSet(1))
	if err != nil {
		t.Fatal(err)
	}
	s.addGfx(ed)
	s.saveGfx(s.curGfx())
	if got := s.gfx.ask.ed.Text(); got != "assets/new.spd" {
		t.Fatalf("Save As strip %q", got)
	}
	s.gfx.ask.submit("assets/pic.spd")
	if s.gfx.lastExport != filepath.Join(root, "assets", "pic.spd") {
		t.Fatalf("lastExport %q (%q)", s.gfx.lastExport, s.status)
	}
	var offered bool
	for _, tt := range s.toasts.list {
		for _, a := range tt.acts {
			offered = offered || a.label == s.tr.T("gfx_act_binary")
		}
	}
	if !offered {
		t.Fatal("no Insert !binary action after Save As")
	}
	if s.curGfx() == nil {
		t.Fatal("the graphics tab is not shown")
	}
	s.disp.Do(ide.CmdGfxInsertBinary)
	if s.curGfx() != nil || s.cur != main || !strings.Contains(string(main.doc.Buf.Bytes()), "pic.spd") {
		t.Fatalf("source not shown or not changed: gfx %v, status %q", s.curGfx() != nil, s.status)
	}
}

// Insert !binary works in a DASM project too (incbin).
func TestInsertBinaryLineDASM(t *testing.T) {
	toml := strings.Replace(musicToml, `"64tass"`, `"dasm"`, 1)
	root := writeProject(t, map[string]string{
		"pagezero.toml": toml, "src/main.asm": "nop\n", "gfx/level.bin": "x"})
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.gfxExported(filepath.Join(root, "gfx", "level.bin"))
	h.s.disp.Do(ide.CmdGfxInsertBinary)
	if got := string(h.s.doc.Buf.Bytes()); !strings.Contains(got, "\tincbin \"../gfx/level.bin\"") {
		t.Fatalf("%q (%q)", got, h.s.status)
	}
}
