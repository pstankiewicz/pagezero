package ui

import (
	"fmt"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/basiccost"
	"pagezero/internal/ide"
	"pagezero/internal/profiler"
	"pagezero/internal/ui/kit"
)

// bcCell waits for the static cost of a line of the shown file.
func bcCell(h *harness, line int) {
	h.t.Helper()
	h.waitFor("the BASIC cost", func() bool {
		h.frame()
		return h.s.ed.Info != nil && h.s.ed.Info(line).OK
	})
}

func TestBasicCostColumns(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\r\n20 goto 10\r\n"}, "main.bas")
	if !h.s.bc.on {
		t.Fatal("the columns are off by default")
	}
	bcCell(h, 1)
	// "10 print 1": link, number, PRINT, " 1", the zero: 8 bytes at $0801.
	c := h.s.ed.Info(0)
	if !c.Basic || c.Addr != 0x801 || c.Bytes != 8 || c.List != 10 || c.Cont || c.Warn {
		t.Fatalf("line 10: %+v", c)
	}
	if c := h.s.ed.Info(1); c.Addr != 0x809 || c.Bytes != 9 || c.List != 10 { // GOTO, " 10"
		t.Fatalf("line 20: %+v", c)
	}
	tip := h.s.ed.InfoTip(0)
	for _, w := range []string{"BASIC line 10 at $0801", "8 bytes", "LIST shows 10 characters", "1 token", "Program: 2 lines, 19 bytes, $0801-$0813."} {
		if !strings.Contains(tip, w) {
			t.Errorf("tip %q lacks %q", tip, w)
		}
	}

	// An edit shows up without saving, after the quiet time.
	h.press(key.NameEnd, key.ModShortcut)
	h.typeText("30 print \"" + strings.Repeat("x", 80) + "\"\n")
	h.waitFor("the new line", func() bool { h.frame(); return h.s.ed.Info(2).OK })
	if c := h.s.ed.Info(2); !c.Warn || c.List != 3+6+82 {
		t.Fatalf("long line: %+v", c)
	}
	if tip := h.s.ed.InfoTip(2); !strings.Contains(tip, "Longer than the screen line (80 characters)") {
		t.Errorf("tip %q", tip)
	}

	// The command switches the columns off and on.
	h.s.runCommand(ide.CmdViewBasicCost)
	h.frame()
	if h.s.bc.on || h.s.ed.Info != nil {
		t.Fatal("columns still on")
	}
	if on, _ := h.s.cmdState(ide.CmdViewBasicCost); !on || h.s.itemChecked(menuItem{cmd: ide.CmdViewBasicCost}) {
		t.Error("toggle state")
	}
	h.s.runCommand(ide.CmdViewBasicCost)
	bcCell(h, 0)
}

func TestBasicCostStructuredShared(t *testing.T) {
	src := "score = 1\nlives = 3\nprint score\ndo\n  print \"a very long text that goes on\"; score; lives\nloop\n"
	h := memProject(t, "pl", map[string]string{"main.sbas": src}, "main.sbas")
	bcCell(h, 5)
	first, cont := h.s.ed.Info(0), h.s.ed.Info(1)
	if !first.Basic || first.Cont || first.Addr != 0x801 || first.Bytes != 9 || first.List != 21 {
		t.Fatalf("first: %+v", first)
	}
	if !cont.Cont || cont.Bytes != 5 {
		t.Fatalf("continued: %+v", cont)
	}
	tip := h.s.ed.InfoTip(1)
	for _, w := range []string{"Linia BASIC-a 10 pod $0801", "Dzieli linię BASIC-a z 2 innymi liniami źródła", "Ta linia źródła dodaje 5 bajtów"} {
		if !strings.Contains(tip, w) {
			t.Errorf("tip %q lacks %q", tip, w)
		}
	}
	if tip := h.s.ed.InfoTip(3); !strings.Contains(tip, "nie powstaje żadna linia") {
		t.Errorf("DO line tip %q", tip)
	}
}

func TestBasicProfileCommandReasons(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 goto 10\n"}, "main.bas")
		want := map[ide.Command]string{
			ide.CmdBasicProfileStart: h.s.tr.T("why_bc_no_machine"),
			ide.CmdBasicProfileStop:  h.s.tr.T("why_bc_not_running"),
			ide.CmdBasicProfileClear: h.s.tr.T("why_bc_no_result"),
		}
		for c, why := range want {
			if on, _ := h.s.cmdState(c); on {
				t.Errorf("%s %s enabled", lang, c)
			}
			if got := h.s.specificReason(c); got != why || got == "" {
				t.Errorf("%s %s: reason %q, want %q", lang, c, got, why)
			}
		}
		for _, c := range ide.BasicCostCommands {
			if title := h.s.cmdTitle(c); title == "" || title == string(c) {
				t.Errorf("%s %s: title %q", lang, c, title)
			}
		}
		if on, _ := h.s.cmdState(ide.CmdViewBasicProfile); !on {
			t.Errorf("%s: the panel command is off", lang)
		}
	}
}

// bcResult hands the window a profile as a finished run does.
func bcInject(h *harness, p *basiccost.Profile) {
	u := &h.s.bc
	u.waitGen = u.gen.Add(1)
	u.mode = bcBuiltin
	h.s.basicProfileResult(bcRun{p: p, gen: u.waitGen})
}

func TestBasicProfilePanel(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 a=1\n20 a=a+1\n30 goto 20\n"}, "main.bas")
	bcCell(h, 2)
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()

	// Empty: it says what fills it.
	h.s.runCommand(ide.CmdViewBasicProfile)
	h.frame()
	if !h.s.bc.panel.visible || !h.s.resultOpen(resBasicProf) {
		t.Fatal("the panel is not open")
	}
	if !strings.Contains(strings.Join(drawn, "\n"), "No BASIC line profile yet") {
		t.Errorf("no empty text in %q", drawn)
	}

	cycles := make([]uint64, 0xFF00)
	counts := make([]uint64, 0xFF00)
	cycles[10], counts[10] = 100, 1
	cycles[20], counts[20] = 6000, 50
	cycles[30], counts[30] = 3900, 50
	bcInject(h, basiccost.FromCounts(cycles, counts, 500, 10500))
	if h.s.bc.mode != bcIdle || h.s.bc.prof == nil {
		t.Fatal("the result was not taken")
	}
	// A late result of the same run is dropped.
	h.s.basicProfileResult(bcRun{p: &basiccost.Profile{}, gen: h.s.bc.gen.Load()})
	if h.s.bc.prof.Total != 10000 {
		t.Fatal("a late result replaced the profile")
	}
	drawn = nil
	h.frame()
	p := &h.s.bc.panel
	if len(p.rows) != 3 || p.rows[0].line != 20 || p.rows[1].line != 30 {
		t.Fatalf("rows %+v", p.rows)
	}
	all := strings.Join(drawn, "\n")
	for _, w := range []string{"Exact, built-in emulator: 10000 cycles, 3 lines", "main.bas:2", "60.0 %", "6000", "50"} {
		if !strings.Contains(all, w) {
			t.Errorf("panel lacks %q", w)
		}
	}
	// The heat and the tooltip of the hot line.
	if hot, cold := h.s.ed.Heat(1), h.s.ed.Heat(0); hot != 1 || cold <= 0 || cold >= hot {
		t.Errorf("heat %v %v", hot, cold)
	}
	if tip := h.s.ed.InfoTip(1); !strings.Contains(tip, "Profile: 60.0 % of the time, 6000 cycles, 50 starts.") {
		t.Errorf("tip %q", tip)
	}

	// S steps from cycles through share and starts to the line; Enter opens the source line of the selection.
	h.s.bc.panel.focusReq = true
	h.frame()
	h.press("S", 0)
	h.frame()
	h.press("S", 0)
	h.frame()
	h.press("S", 0) // round to the line column, ascending
	h.frame()
	if p.sortCol != bcColLine || !p.asc || p.rows[0].line != 10 {
		t.Fatalf("sort %d %v %+v", p.sortCol, p.asc, p.rows)
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	h.press(key.NameReturn, 0)
	h.frame()
	h.frame()
	if ln, _ := h.s.ed.Caret(); ln != 2 {
		t.Errorf("caret on line %d, want 2", ln)
	}

	// Clear drops the result; Escape closes the panel.
	h.s.runCommand(ide.CmdBasicProfileClear)
	if h.s.bc.prof != nil || h.s.ed.Heat(1) != 0 {
		t.Fatal("not cleared")
	}
	h.s.bc.panel.focusReq = true
	h.frame()
	h.press(key.NameEscape, 0)
	h.frame()
	h.frame()
	if h.s.bc.panel.visible {
		t.Fatal("Escape did not close the panel")
	}
}

func TestBasicProfilePanelBySub(t *testing.T) {
	src := "for i = 1 to 3\n  call inner()\n  call outer()\nnext\nend\nsub inner()\n  x = x + 1\nend sub\nsub outer()\n  y = y + 1\n  call inner()\nend sub\n"
	h := memProject(t, "en", map[string]string{"main.sbas": src}, "main.sbas")
	bcCell(h, 9)
	inner, outer := h.s.ed.Info(6), h.s.ed.Info(9)
	st, _ := h.s.bcStatic(h.s.cur)
	ci, co := st.Cell("main.sbas", 6), st.Cell("main.sbas", 9)
	if !inner.OK || !outer.OK || ci.Basic == co.Basic {
		t.Fatalf("cells %+v %+v", ci, co)
	}
	cycles, counts := make([]uint64, 0xFF00), make([]uint64, 0xFF00)
	cycles[st.Lines[0].Number], counts[st.Lines[0].Number] = 100, 1
	cycles[ci.Basic], counts[ci.Basic] = 600, 6
	cycles[co.Basic], counts[co.Basic] = 300, 3
	bcInject(h, basiccost.FromCounts(cycles, counts, 0, 1000))
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	h.s.runCommand(ide.CmdViewBasicProfile) // shown already: this closes it
	h.s.runCommand(ide.CmdViewBasicProfile)
	h.frame()
	h.press("P", 0)
	h.frame()
	p := &h.s.bc.panel
	if !p.bySub || len(p.rows) != 2 || p.rows[0].name != "sub inner" || p.rows[0].count != 6 || p.rows[1].name != "sub outer" {
		t.Fatalf("rows %+v", p.rows)
	}
	all := strings.Join(drawn, "\n")
	for _, w := range []string{"calls to other SUBs are not included", "sub inner", "main.sbas:6", "60.0 %"} {
		if !strings.Contains(all, w) {
			t.Errorf("panel lacks %q", w)
		}
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameReturn, 0)
	h.frame()
	h.frame()
	if ln, _ := h.s.ed.Caret(); ln != 8 {
		t.Errorf("caret on line %d, want 8 (sub outer)", ln)
	}
	h.press("P", 0)
	h.frame()
	if p.bySub || len(p.rows) != 3 {
		t.Fatalf("back to lines: %+v", p.rows)
	}
}

// R69-P3: the mouse wheel scrolls the BASIC Profile list although the
// selection (row 0) stays where it is; a key move shows the selection again.
func TestBasicProfilePanelWheelScrolls(t *testing.T) {
	var src strings.Builder
	for i := 1; i <= 80; i++ {
		fmt.Fprintf(&src, "%d a=a+%d\n", i*10, i)
	}
	h := memProject(t, "en", map[string]string{"main.bas": src.String()}, "main.bas")
	bcCell(h, 2)
	cycles, counts := make([]uint64, 0xFF00), make([]uint64, 0xFF00)
	for i := 1; i <= 80; i++ {
		cycles[i*10], counts[i*10] = uint64(1000-i), 1
	}
	bcInject(h, basiccost.FromCounts(cycles, counts, 0, 80000))
	h.frame()
	h.frame()
	p := &h.s.bc.panel
	if len(p.rows) != 80 || p.sel != 0 || p.top != 0 || p.vis >= 80 {
		t.Fatalf("rows %d sel %d top %d vis %d", len(p.rows), p.sel, p.top, p.vis)
	}
	moved := false
	for y := h.size.Y - 8; y > h.size.Y/2 && !moved; y -= 12 {
		h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(300, float32(y)), Scroll: f32.Pt(0, 30)})
		h.frame()
		h.frame()
		moved = p.top > 0
	}
	if !moved {
		t.Fatal("the wheel did not scroll the list")
	}
	if p.sel != 0 {
		t.Errorf("the wheel moved the selection to %d", p.sel)
	}
	top := p.top
	h.frame()
	if p.top != top {
		t.Errorf("a frame moved the list from %d to %d", top, p.top)
	}
	p.focusReq = true
	h.frame()
	h.press(key.NameDownArrow, 0)
	h.frame()
	if p.sel != 1 || p.top > p.sel || p.sel >= p.top+p.vis {
		t.Errorf("the key move did not show the selection: sel %d top %d", p.sel, p.top)
	}
}

// R69-R4: a BASIC line profile colours the BASIC lines of a .sbas file and
// leaves the heat of the routine profiler on the other lines (asm blocks).
func TestBasicProfileKeepsRoutineHeatOnAsmLines(t *testing.T) {
	src := "print 1\nasm $c000\n  a9 00\n  60\nend asm\nend\n"
	h := memProject(t, "en", map[string]string{"main.sbas": src}, "main.sbas")
	bcCell(h, 1)
	rel := h.s.relPath(h.s.cur)
	h.s.keep.a = &profiler.Analysis{MaxLine: 7, Heat: map[string]map[int]uint64{rel: {1: 7, 3: 7}}}
	if got := h.s.heatAt(h.s.cur, 2); got != 1 {
		t.Fatalf("routine heat before the BASIC profile: %v", got)
	}
	st, _ := h.s.bcStatic(h.s.cur)
	cycles, counts := make([]uint64, 0xFF00), make([]uint64, 0xFF00)
	cycles[st.Lines[0].Number], counts[st.Lines[0].Number] = 100, 1
	bcInject(h, basiccost.FromCounts(cycles, counts, 0, 100))
	if got := h.s.heatAt(h.s.cur, 0); got != 1 {
		t.Errorf("BASIC heat on the measured line: %v", got)
	}
	// a line the BASIC profile does not cover keeps the routine heat
	if got := h.s.basicHeat(h.s.cur, 2); got != 0 {
		t.Fatalf("the asm line has BASIC heat: %v", got)
	}
	if got := h.s.heatAt(h.s.cur, 2); got != 1 {
		t.Errorf("routine heat lost under the BASIC profile: %v", got)
	}
}

// R69-R5: closing a document drops its static cost.
func TestBasicCostSnapDroppedOnClose(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	bcCell(h, 0)
	od := h.s.cur
	if h.s.bc.snaps[od] == nil {
		t.Fatal("no static cost kept")
	}
	h.s.forgetDoc(od)
	if _, ok := h.s.bc.snaps[od]; ok {
		t.Error("the closed document is still in bc.snaps")
	}
}

// R69-R6: every column heading, with its sort arrow, fits its column in both
// languages, for the lines and for the SUBs.
func TestBasicProfileHeadingsFitTheirColumns(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 a=1\n20 goto 10\n"}, "main.bas")
		bcCell(h, 1)
		cycles, counts := make([]uint64, 0xFF00), make([]uint64, 0xFF00)
		cycles[10], counts[10] = 10, 1
		bcInject(h, basiccost.FromCounts(cycles, counts, 0, 10))
		p := &h.s.bc.panel
		for _, by := range []bool{false, true} {
			p.bySub, p.built = by, nil
			h.frame()
			h.frame()
			for c := range bcCols {
				if p.heads[c] == "" {
					t.Fatalf("%s: no heading %d", lang, c)
				}
				need := h.s.btnW(h.gtxNow(), btnSpec{label: p.heads[c] + " \u25BC", variant: kit.Ghost, size: kit.Small})
				if p.colW[c] < need {
					t.Errorf("%s bySub=%v: %q needs %d px, the column has %d", lang, by, p.heads[c], need, p.colW[c])
				}
			}
		}
	}
}
