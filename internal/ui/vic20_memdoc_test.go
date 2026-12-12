package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// vicProject opens a VIC-20 project with the given source files.
func vicProject(t *testing.T, lang string, files map[string]string, main string) *harness {
	t.Helper()
	files["pagezero.toml"] = "name = \"v\"\nmachine = \"vic20\"\n[[targets]]\nname = \"main\"\nsources = [\"" + main + "\"]\n"
	root := writeProject(t, files)
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Path: root}, func() {})
	h.frame()
	h.frame()
	h.waitFor(main+" shown", func() bool { return strings.HasSuffix(h.s.doc.Path, main) })
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	return h
}

// The memory documentation of a VIC-20 project is the VIC-20's on every
// path: the hover, F1, the context menu, BASIC POKE arguments, and the
// finding explanations.
func TestVIC20ProjectUsesItsOwnMemoryDocs(t *testing.T) {
	const asm = "\t* = $1001\n\tlda #8\n\tsta $900f\n\tsta $d020\n\trts\n"
	h := vicProject(t, "en", map[string]string{"main.asm": asm}, "main.asm")
	if set := h.s.memSet(); set.Machine != "vic20" {
		t.Fatalf("documentation of %q", set.Machine)
	}
	// Hover.
	off := h.at("$900f")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	got := h.s.ed.HoverText()
	if !strings.Contains(got, "VICCRF") || strings.Contains(got, "EXTCOL") {
		t.Errorf("hover:\n%s", got)
	}
	// F1.
	h.at("$900f")
	h.s.helpSymbol()
	if !h.s.help.visible || !strings.Contains(h.s.help.md, "Border colour, reverse mode and background colour") {
		t.Errorf("F1 shows %q", h.s.help.md)
	}
	if a, ok := h.s.help.cellAddr(); !ok || a != 0x900F {
		t.Errorf("help cell %x %v", a, ok)
	}
	// Context menu.
	h.at("$900f")
	if !h.s.disp.Do(ide.CmdEditContextMenu) {
		t.Fatal("no handler")
	}
	h.frame()
	h.frame()
	m := &h.s.menu
	if m.pop == nil || !m.ctx {
		t.Fatal("no context menu")
	}
	if first := m.pop.items[0].label; first != "Memory cell: $900F VICCRF" {
		t.Errorf("first item %q", first)
	}
	// An address that is no VIC-20 register has no C64 name.
	off = h.at("$d020")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	if strings.Contains(h.s.ed.HoverText(), "EXTCOL") {
		t.Errorf("C64 name on the VIC-20:\n%s", h.s.ed.HoverText())
	}
	// The finding explanation of an address.
	if md := h.s.memoryHelp(0x9005); !strings.Contains(md, "VICCR5") {
		t.Errorf("memoryHelp:\n%s", md)
	}
}

// A POKE address in BASIC V2 of a VIC-20 project is documented as a VIC-20
// cell, and the scan knows the VIC-20's BASIC memory.
func TestVIC20BasicPokeCell(t *testing.T) {
	h := vicProject(t, "en", map[string]string{"p.bas": "10 poke 36879,8\n"}, "p.bas")
	off := h.at("36879")
	refs := h.s.memRefs(h.s.cur, off)
	found := false
	for _, r := range refs {
		found = found || r.Known && r.Addr == 0x900F
	}
	if !found {
		t.Fatalf("POKE 36879 refs: %+v", refs)
	}
	if md := h.s.memMarkdown(h.s.cur, refs[0], true); !strings.Contains(md, "VICCRF") {
		t.Errorf("POKE doc:\n%s", md)
	}
	doc, _ := h.s.memScan(h.s.cur)
	if doc == nil {
		t.Fatal("no scan")
	}
}

// The Polish documentation exists for the VIC-20 too.
func TestVIC20MemoryDocsPolish(t *testing.T) {
	h := vicProject(t, "pl", map[string]string{"main.asm": "\t* = $1001\n\tsta $900f\n"}, "main.asm")
	off := h.at("$900f")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	if got := h.s.ed.HoverText(); !strings.Contains(got, "Kolor ramki, tryb negatywu") {
		t.Errorf("hover:\n%s", got)
	}
}
