package ui

// More of the C64 Studio plugin's test_cview.py (MIT, see
// THIRD_PARTY_NOTICES.md), ported for the native panel: the runtime routine
// tooltips, hover and click back to the line, and the optimisation choice
// of each tab.

import (
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/editor/view"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/preview"
)

const previewCProject = "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\noptimize = \"speed\"\nsources = [\"main.c\", \"other.c\"]\n"

func previewCCompilerHarness(t *testing.T) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": previewCProject,
		"main.c":        "int main(void) {\n    f(1);\n    return 0;\n}\n",
		"other.c":       "int g(void) {\n    return 1;\n}\n",
	})
	h := newHarness(t, root, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	return h
}

// previewCListing is what cc65 makes of main.c, by hand: f(1) is a call
// through the runtime library (line 2), the return is line 3.
func previewCListing() *preview.Listing {
	l := &preview.Listing{Tool: "cc65", Optimize: "speed"}
	l.Add(preview.Row{Kind: preview.KindHeader, Addr: 0x0800, Text: "_main:", File: "main.c", Line: 2})
	l.Add(preview.Row{Kind: preview.KindInstr, Addr: 0x0800, Size: 3, Bytes: []byte{0x20, 0x00, 0x09}, Cycles: 6, Text: "JSR pushax", File: "main.c", Line: 2, Runtime: "pushax"})
	l.Add(preview.Row{Kind: preview.KindInstr, Addr: 0x0803, Size: 3, Bytes: []byte{0x4C, 0x00, 0x0A}, Cycles: 3, Text: "JMP incsp2", File: "main.c", Line: 3, Runtime: "incsp2"})
	l.Add(preview.Row{Kind: preview.KindInstr, Addr: 0x0806, Size: 2, Bytes: []byte{0xB1, 0x02}, Cycles: 5, Extra: m6502.ExtraPage, Text: "LDA ($02),Y", File: "main.c", Line: 3})
	l.Add(preview.Row{Kind: preview.KindInstr, Addr: 0x0808, Size: 3, Bytes: []byte{0x20, 0x00, 0x0B}, Cycles: 6, Text: "JSR _g", File: "main.c", Line: 3})
	l.Index()
	return l
}

func showCListing(t *testing.T, h *harness) *preview.Listing {
	t.Helper()
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	p := &h.s.prev
	l := previewCListing()
	p.out, p.have, p.waiting, p.stale = preview.Outcome{Provider: "c", Entry: "main.c", Listing: l}, true, false, false
	p.entry = "main.c"
	h.frame()
	h.frame()
	return l
}

func previewMove(h *harness, k, x int) {
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: previewRowPos(h, k, x)})
	h.frame()
	h.frame()
}

// test_runtime_routines (the tooltip): an instruction row tells its cycles
// and bytes; a call into the runtime library names the routine, says what it
// does and that its own cycles are not counted.
func TestParityPreviewRuntimeTooltip(t *testing.T) {
	h := previewCCompilerHarness(t)
	l := showCListing(t, h)

	tip := h.s.previewTip(l, 1)
	if len(tip) != 4 || tip[0] != "JSR pushax: 6 cycles, 3 bytes" {
		t.Fatalf("tip of jsr pushax: %q", tip)
	}
	if tip[1] != "calls cc65's runtime routine pushax" || !strings.Contains(tip[2], "pushes the int in A / X") ||
		!strings.Contains(tip[3], "not counted") {
		t.Errorf("tip of jsr pushax: %q", tip)
	}
	if tip := h.s.previewTip(l, 2); len(tip) < 2 || tip[1] != "jumps to cc65's runtime routine incsp2" {
		t.Errorf("tip of jmp incsp2: %q", tip)
	}
	if tip := h.s.previewTip(l, 3); len(tip) != 1 || !strings.Contains(tip[0], "5-6 cycles") {
		t.Errorf("tip of lda (zp),y: %q", tip)
	}
	if tip := h.s.previewTip(l, 4); len(tip) != 1 { // a C function: no runtime lines
		t.Errorf("tip of jsr _g: %q", tip)
	}
	if h.s.previewTip(l, 0) != nil || h.s.previewTip(l, 99) != nil {
		t.Error("a label row has a tip")
	}
	// The tip is drawn while the pointer is on the row.
	previewMove(h, 1, 300)
	if h.s.prev.hoverRow != 1 {
		t.Fatalf("hover row %d", h.s.prev.hoverRow)
	}
}

// Every routine with a description has it in both languages; the English
// message says what the Go table says and the Polish one is a translation.
func TestRuntimeDescriptionsInBothLanguages(t *testing.T) {
	names := preview.RuntimeNames()
	if len(names) < 100 {
		t.Fatalf("only %d routines", len(names))
	}
	texts := map[string]*state{}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		texts[lang] = &state{tr: tr}
	}
	for _, n := range names {
		base, arg, fam, ok := preview.RuntimeRoutine(n)
		if !ok {
			t.Fatalf("%s: no routine", n)
		}
		want, _ := preview.RuntimeHelp(n)
		en := texts["en"].runtimeText(base, arg, fam)
		pl := texts["pl"].runtimeText(base, arg, fam)
		if en != want {
			t.Errorf("%s: en %q, want %q", n, en, want)
		}
		if pl == "" || strings.HasPrefix(pl, "rt_") || strings.Contains(pl, "{{") {
			t.Errorf("%s: pl %q", n, pl)
		}
		if pl == en {
			t.Errorf("%s: pl is not translated: %q", n, pl)
		}
	}
	if _, _, _, ok := preview.RuntimeRoutine("incsp9"); ok {
		t.Error("incsp9 is a routine")
	}
}

// test_hover_and_click_go_to_the_c_line: pointing at a row lights its line in
// the editor, leaving clears it, a click moves the caret to the line.
func TestParityPreviewHoverAndClickGoToTheCLine(t *testing.T) {
	h := previewCCompilerHarness(t)
	showCListing(t, h)
	ed := h.s.cur.ed

	previewMove(h, 2, 300) // JMP incsp2, line 3
	if ed.Band != 3 {
		t.Fatalf("band on line %d, want 3", ed.Band)
	}
	previewMove(h, 1, 300) // JSR pushax, line 2
	if ed.Band != 2 {
		t.Fatalf("band on line %d, want 2", ed.Band)
	}
	h.router.Queue(pointer.Event{Kind: pointer.Leave, Source: pointer.Mouse, Position: previewRowPos(h, 1, 300)})
	h.frame()
	h.frame()
	if ed.Band != 0 || h.s.prev.hoverRow != -1 {
		t.Errorf("band %d hover %d after the pointer left", ed.Band, h.s.prev.hoverRow)
	}
	// The header and the space under the rows are not rows.
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: previewRowPos(h, -1, 300)})
	h.frame()
	h.frame()
	if h.s.prev.hoverRow != -1 || ed.Band != 0 {
		t.Errorf("hover %d band %d over the header", h.s.prev.hoverRow, ed.Band)
	}
	previewMove(h, 3, 300)
	previewClick(h, previewRowPos(h, 3, 300))
	if line, _ := h.s.ed.Caret(); line != 2 {
		t.Errorf("caret on line %d (0-based), want 2", line)
	}
	// Hiding the panel clears the band.
	previewMove(h, 1, 300)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	if ed.Band != 0 {
		t.Errorf("band %d with the panel hidden", ed.Band)
	}
}

// The band is lit in every view of the document (the groups of a split) and
// cleared in all of them.
func TestPreviewBandInEverySplitView(t *testing.T) {
	h := previewCCompilerHarness(t)
	if !h.s.splitFocused(true) {
		t.Fatal("no split")
	}
	showCListing(t, h)
	var eds []*view.Editor
	for _, g := range h.s.groups() {
		for _, tb := range g.tabs {
			if tb.od == h.s.cur {
				eds = append(eds, tb.ed)
			}
		}
	}
	if len(eds) != 2 || eds[0] == eds[1] {
		t.Fatalf("views of the document: %d", len(eds))
	}
	previewMove(h, 2, 300)
	for i, e := range eds {
		if e.Band != 3 {
			t.Errorf("view %d: band %d, want 3", i, e.Band)
		}
	}
	h.router.Queue(pointer.Event{Kind: pointer.Leave, Source: pointer.Mouse, Position: previewRowPos(h, 2, 300)})
	h.frame()
	h.frame()
	for i, e := range eds {
		if e.Band != 0 {
			t.Errorf("view %d: band %d after leaving", i, e.Band)
		}
	}
}

// test_a_compile_fills_the_pane: the status names the compiler, the
// optimisation and the file; the rows carry cost, line and routine.
func TestParityPreviewCompileFillsThePane(t *testing.T) {
	h := previewCCompilerHarness(t)
	showCListing(t, h)
	got, _ := h.s.previewStatus()
	if !strings.HasPrefix(got, "main.c · cc65 speed · 5 rows") {
		t.Errorf("status %q", got)
	}
	// The sum of a line: line 3 is jmp (3), lda (zp),y (5-6), jsr (6).
	l := h.s.prev.listing()
	s := preview.SumLines(l, "main.c", 3, 3)
	if s.MinCycles != 14 || s.MaxCycles != 15 || s.Bytes != 8 {
		t.Errorf("line 3: %+v", s)
	}
}

// test_the_pane_s_optimisation: the panel starts at the target's level and
// the button steps through the levels; the request carries the level, the
// project is not changed, and a name that is no level is refused.
func TestParityPreviewOptimisationChoice(t *testing.T) {
	h := previewCCompilerHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	h.frame()
	od := h.s.cur
	if got := h.s.previewOptOf(od); got != "speed" {
		t.Fatalf("default level %q, want the target's: speed", got)
	}
	if got := h.s.previewRequest(od, "main.c").Options["optimize"]; got != "speed" {
		t.Errorf("request level %q", got)
	}
	// The levels are offered in order, and the button label says the level.
	h.frame()
	var haveBtn bool
	for _, b := range h.s.prev.btns {
		haveBtn = haveBtn || b.id == btnOpt
	}
	if !haveBtn {
		t.Fatal("no optimisation button on a C file")
	}
	// A click on the button opens the menu of the four levels with the one in
	// use selected and marked; the menu is the menu bar's, so the keyboard
	// works: Down and Enter choose, Escape closes.
	previewClick(h, previewBtnPos(t, h, btnOpt))
	m := &h.s.menu
	if m.pop == nil || len(m.pop.items) != 4 || m.pop.sel != 3 {
		t.Fatalf("menu: %+v", m.pop)
	}
	for i, it := range m.pop.items {
		if marked := strings.HasPrefix(it.label, "✓"); marked != (i == 3) {
			t.Errorf("row %d %q", i, it.label)
		}
	}
	if m.pop.items[0].label != "   default" || m.pop.items[2].label != "   size" {
		t.Errorf("labels: %+v", m.pop.items)
	}
	h.s.menuKey(key.NameDownArrow) // wraps to the first row
	h.s.menuKey(key.NameDownArrow) // none
	h.s.menuKey(key.NameReturn)
	if m.pop != nil {
		t.Error("the menu stayed open after Enter")
	}
	if got := h.s.previewOptOf(od); got != "none" {
		t.Errorf("after the menu: %q", got)
	}
	if got := h.s.previewRequest(od, "main.c").Options["optimize"]; got != "none" {
		t.Errorf("request level after the menu %q", got)
	}
	// The command opens it too, and Escape leaves the level alone.
	if !h.s.cmdEnabled(ide.CmdPreviewOptimize) {
		t.Fatal("the command is off on a C file with the panel open")
	}
	h.s.disp.Do(ide.CmdPreviewOptimize)
	if m.pop == nil || m.pop.sel != 1 {
		t.Fatalf("menu from the command: %+v", m.pop)
	}
	h.s.menuKey(key.NameEscape)
	if m.pop != nil || h.s.previewOptOf(od) != "none" {
		t.Errorf("escape: menu %v level %q", m.pop, h.s.previewOptOf(od))
	}
	// A row can be picked by its action as well (a mouse click on it).
	h.s.previewOptItems(od)[2].act()
	if got := h.s.previewOptOf(od); got != "size" {
		t.Errorf("row action: %q", got)
	}
	h.s.previewSetOpt(od, "speed")
	// A level the panel does not offer changes nothing.
	for _, bad := range []string{"-O3; rm -rf /", "-Oirs", "", "fast", "SPEED"} {
		if h.s.previewSetOpt(od, bad) {
			t.Errorf("%q was accepted", bad)
		}
	}
	if got := h.s.previewOptOf(od); got != "speed" {
		t.Errorf("level %q after refused names", got)
	}
	// The project file keeps its own level.
	if tt, ok := h.s.ws.Project.Target(ide.PickTarget(h.s.ws.Project, od.doc.Path)); !ok || tt.Optimize != "speed" {
		t.Errorf("target changed: %+v", tt)
	}
	// The button label shows the level in both languages.
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"cmd_preview_optimize", "preview_opt_default", "preview_opt_none", "preview_opt_size", "preview_opt_speed", "preview_btn_opt", "preview_stats_c", "preview_tip_cost", "preview_tip_call", "preview_tip_jump", "preview_tip_not_counted"} {
			if v := tr.T(k); v == "" || v == k || strings.Contains(v, "missing") {
				t.Errorf("%s: key %s gives %q", lang, k, v)
			}
		}
	}
}

// test_a_tab_keeps_its_choice: each editor tab keeps its own level; a tab
// that was never given one follows the target.
func TestParityPreviewTabKeepsItsChoice(t *testing.T) {
	h := previewCCompilerHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	first := h.s.cur
	if !h.s.previewSetOpt(first, "size") {
		t.Fatal("size refused")
	}
	other, err := h.s.openFile(filepath.Join(h.s.ws.Project.Root, "other.c"))
	if err != nil {
		t.Fatal(err)
	}
	h.s.show(other)
	h.frame()
	if got := h.s.previewOptOf(other); got != "speed" {
		t.Errorf("a new tab has level %q, want the target's", got)
	}
	if !h.s.previewSetOpt(other, "none") {
		t.Fatal("none refused")
	}
	h.s.show(first)
	h.frame()
	if got := h.s.previewOptOf(first); got != "size" {
		t.Errorf("first tab level %q after the switch, want size", got)
	}
	if got := h.s.previewRequest(first, "main.c").Options["optimize"]; got != "size" {
		t.Errorf("request of the first tab: %q", got)
	}
	if got := h.s.previewOptOf(other); got != "none" {
		t.Errorf("second tab level %q, want none", got)
	}
	if got := h.s.previewRequest(other, "other.c").Options["optimize"]; got != "none" {
		t.Errorf("request of the second tab: %q", got)
	}
}
