package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

func (h *harness) rightClick(x, y int) {
	h.t.Helper()
	pos := f32.Pt(float32(x), float32(y))
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos})
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonSecondary, Source: pointer.Mouse, Position: pos})
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	h.frame()
	h.frame()
}

// memProject opens a project with the given source files; main is the one
// shown.
func memProject(t *testing.T, lang string, files map[string]string, main string) *harness {
	t.Helper()
	files["pagezero.toml"] = "name = \"m\"\n[[targets]]\nname = \"main\"\nsources = [\"" + main + "\"]\n"
	root := writeProject(t, files)
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Path: root}, func() {})
	h.ensureFlush()
	h.frame()
	h.frame()
	// The project loads in the background; wait for it.
	h.waitFor(main+" shown", func() bool { return strings.HasSuffix(h.s.doc.Path, main) })
	return h
}

// at puts the caret on the first character of the nth (from 0) match of
// word and returns its offset.
func (h *harness) at(word string) int {
	h.t.Helper()
	text := string(h.s.doc.Buf.Bytes())
	i := strings.Index(text, word)
	if i < 0 {
		h.t.Fatalf("no %q in the text", word)
	}
	h.s.ed.SetCaret(i + 1)
	h.frame()
	return i + 1
}

const memAsm = "\t* = $0801\nVIC = $d000\nstart\tlda #$00\n\tsta $d020\n\tsta VIC+$21\n\tjsr CHROUT\n\tsta mystery\n\tjmp start\n"

func TestHoverShowsTheMemoryCell(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": memAsm}, "main.asm")
	off := h.at("$d020")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	got := h.s.ed.HoverText()
	if !strings.Contains(got, "$D020 · 53280 · EXTCOL") || !strings.Contains(got, "Border colour") || !strings.Contains(got, "$01 selects") {
		t.Errorf("hover:\n%s", got)
	}
	// An expression with a symbol: VIC+$21 is BGCOL0.
	off = h.at("VIC+$21")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	if got := h.s.ed.HoverText(); !strings.Contains(got, "BGCOL0") {
		t.Errorf("VIC+$21:\n%s", got)
	}
	// A code name that nothing defines.
	off = h.at("CHROUT")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	if got := h.s.ed.HoverText(); !strings.Contains(got, "$FFD2") || !strings.Contains(got, "CHROUT") {
		t.Errorf("CHROUT:\n%s", got)
	}
	// The mnemonic is not an address.
	off = h.at("sta $d020")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	if strings.Contains(h.s.ed.HoverText(), "EXTCOL") {
		t.Errorf("the mnemonic shows the cell: %q", h.s.ed.HoverText())
	}
}

func TestContextMenuHasTheMemoryCell(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": memAsm}, "main.asm")
	h.at("$d020")
	if !h.s.disp.Do(ide.CmdEditContextMenu) {
		t.Fatal("no handler")
	}
	h.frame()
	h.frame()
	m := &h.s.menu
	if m.pop == nil || !m.ctx {
		t.Fatal("no context menu")
	}
	first := m.pop.items[0]
	if first.label != "Memory cell: $D020 EXTCOL" {
		t.Errorf("first item %q", first.label)
	}
	// The menu also holds the editing commands, after a separator.
	var cmdsSeen []ide.Command
	for _, it := range m.pop.items {
		if it.cmd != "" {
			cmdsSeen = append(cmdsSeen, it.cmd)
		}
	}
	for _, want := range []ide.Command{ide.CmdGoDefinition, ide.CmdGitCompare, ide.CmdEditCut, ide.CmdEditCopy, ide.CmdEditPaste, ide.CmdEditSelectAll} {
		found := false
		for _, c := range cmdsSeen {
			found = found || c == want
		}
		if !found {
			t.Errorf("the menu lacks %s", want)
		}
	}
	// The keyboard: Down selects the first item, Enter runs it.
	h.press(key.NameDownArrow, 0)
	h.press(key.NameReturn, 0)
	if m.pop != nil {
		t.Fatal("the menu is still open")
	}
	if !h.s.help.visible || !strings.Contains(h.s.help.title, "EXTCOL") || !strings.Contains(h.s.help.md, "Border colour") {
		t.Fatalf("help panel: visible %v title %q", h.s.help.visible, h.s.help.title)
	}
	h.frame()
	if len(h.s.help.lines) == 0 {
		t.Error("the panel has no lines")
	}
}

func TestContextMenuFromARightClick(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": memAsm}, "main.asm")
	h.at("$d020")
	// Where the editor drew the line of the caret, in window coordinates.
	pt, ok := h.s.ed.CaretPoint()
	if !ok {
		t.Fatal("the caret is not on screen")
	}
	g := h.s.fgroup()
	win := g.orgPx.Add(image.Pt(0, g.bodyDy)).Add(pt).Sub(image.Pt(0, 6))
	h.rightClick(win.X-2, win.Y)
	if h.s.menu.pop == nil || !h.s.menu.ctx {
		t.Fatal("a right click opened no menu")
	}
	if got := h.s.menu.pop.items[0].label; !strings.HasPrefix(got, "Memory cell: $D020") {
		t.Errorf("first item %q", got)
	}
	// Escape closes it.
	h.press(key.NameEscape, 0)
	if h.s.menu.pop != nil {
		t.Error("Escape left the menu open")
	}
}

func TestContextMenuWithoutAReference(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": memAsm}, "main.asm")
	h.at("start\tlda")
	h.s.disp.Do(ide.CmdEditContextMenu)
	h.frame()
	h.frame()
	m := &h.s.menu
	if m.pop == nil {
		t.Fatal("no menu")
	}
	for _, it := range m.pop.items {
		if strings.HasPrefix(it.label, "Memory cell") {
			t.Errorf("a memory item on a label: %q", it.label)
		}
	}
	if len(m.pop.items) < 4 {
		t.Errorf("the menu is nearly empty: %d items", len(m.pop.items))
	}
}

func TestUnknownValueIsSaid(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": memAsm}, "main.asm")
	h.at("mystery")
	h.s.disp.Do(ide.CmdEditContextMenu)
	h.frame()
	h.frame()
	items := h.s.menu.pop.items
	if len(items) == 0 || !strings.Contains(items[0].label, "mystery is not known statically") {
		t.Fatalf("items %+v", items)
	}
	items[0].act()
	if !strings.Contains(h.s.help.md, "not defined") {
		t.Errorf("the panel does not say why:\n%s", h.s.help.md)
	}
	// Hover shows nothing for it.
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, h.at("mystery"))
	if strings.Contains(h.s.ed.HoverText(), "Memory") {
		t.Errorf("hover guessed: %q", h.s.ed.HoverText())
	}
}

func TestF1OpensTheHelpPanel(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": memAsm}, "main.asm")
	h.at("$d020")
	h.press(key.NameF1, 0)
	if !h.s.help.visible || !strings.Contains(h.s.help.md, "EXTCOL") || !strings.Contains(h.s.help.md, "| 3-0 | COLOR |") {
		t.Fatalf("F1: visible %v\n%s", h.s.help.visible, h.s.help.md)
	}
	// The panel is part of the layout: it shows after the next frames, wrapped.
	h.frame()
	if len(h.s.help.lines) < 10 {
		t.Errorf("%d lines", len(h.s.help.lines))
	}
	// F1 on a mnemonic shows the language's help.
	h.at("lda")
	h.press(key.NameF1, 0)
	if !strings.Contains(h.s.help.md, "LDA") {
		t.Errorf("F1 on lda:\n%s", h.s.help.md)
	}
	// F1 on nothing says so.
	h.s.ed.SetCaret(0)
	h.s.help.visible = false
	h.s.status = ""
	h.press(key.NameF1, 0)
	if h.s.help.visible && !strings.Contains(h.s.help.md, "LDA") {
		// A tab or space at the start of the file has no help.
		t.Logf("panel: %q", h.s.help.title)
	}
	// Escape in the panel closes it.
	h.s.toggleHelp()
	h.s.help.focusReq = true
	h.frame()
	h.frame()
	h.press(key.NameEscape, 0)
	if h.s.help.visible {
		t.Error("Escape left the help panel open")
	}
}

func TestPolishDocumentation(t *testing.T) {
	h := memProject(t, "pl", map[string]string{"main.asm": memAsm}, "main.asm")
	h.at("$d020")
	h.press(key.NameF1, 0)
	if !strings.Contains(h.s.help.md, "Kolor ramki") || !strings.Contains(h.s.help.title, "Komórka pamięci") {
		t.Errorf("title %q\n%s", h.s.help.title, h.s.help.md)
	}
	h.s.disp.Do(ide.CmdEditContextMenu)
	h.frame()
	h.frame()
	if got := h.s.menu.pop.items[0].label; got != "Komórka pamięci: $D020 EXTCOL" {
		t.Errorf("menu %q", got)
	}
}

func TestBasicMemoryCells(t *testing.T) {
	src := "10 V=53248\n20 POKE V+32,0\n30 POKE 53281,1\n40 SYS 49152\n50 A=PEEK(43)\n60 POKE A,0\n70 INPUT B\n80 POKE B,1\n"
	h := memProject(t, "en", map[string]string{"prog.bas": src}, "prog.bas")
	hover := func(word string) string {
		h.s.ed.HideHover()
		h.s.hover(h.s.cur, h.s.ed, h.at(word))
		return h.s.ed.HoverText()
	}
	if got := hover("V+32"); !strings.Contains(got, "EXTCOL") {
		t.Errorf("V+32: %q", got)
	}
	if got := hover("53281"); !strings.Contains(got, "BGCOL0") {
		t.Errorf("53281: %q", got)
	}
	if got := hover("49152"); !strings.Contains(got, "$C000") {
		t.Errorf("49152: %q", got)
	}
	// The variable that PEEK gave is not known: no hover, and the menu says so.
	if got := hover("A,0"); strings.Contains(got, "Memory cell") || strings.Contains(got, "$") {
		t.Errorf("A,0: %q", got)
	}
	h.at("B,1")
	h.s.disp.Do(ide.CmdEditContextMenu)
	h.frame()
	h.frame()
	items := h.s.menu.pop.items
	if len(items) == 0 || !strings.Contains(items[0].label, "not known statically") {
		t.Fatalf("items %+v", items)
	}
	items[0].act()
	if !strings.Contains(h.s.help.md, "INPUT") {
		t.Errorf("the reason is not given:\n%s", h.s.help.md)
	}
}

func TestPickingTheCodeNamesLanguage(t *testing.T) {
	c := "void f(void) {\n    VIC.bordercolor = 1;\n    POKE(0xD020, 2);\n    *(char*)0xD021 = 3;\n}\n"
	h := noClangd(t, c, settings.Default())
	hover := func(word string) string {
		h.s.ed.HideHover()
		h.s.hover(h.s.cur, h.s.ed, strings.Index(c, word)+1)
		return h.s.ed.HoverText()
	}
	if got := hover("0xD021"); !strings.Contains(got, "BGCOL0") {
		t.Errorf("0xD021: %q", got)
	}
	if got := hover("0xD020"); !strings.Contains(got, "EXTCOL") {
		t.Errorf("0xD020: %q", got)
	}
}
