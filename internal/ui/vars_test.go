package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
	"pagezero/internal/varalloc"
)

const uiVars = `[[vars]]
name = "src"
type = "ptr"
kind = "zp"
group = "game"

[[vars]]
name = "lives"
kind = "zp"
group = "game"
address = 0xA0
`

func varsHarness(t *testing.T, lang, vars string) *harness {
	t.Helper()
	files := map[string]string{"main.asm": "\t* = $0801\n\trts\n"}
	if vars != "" {
		files["vars.toml"] = vars
	}
	h := memProject(t, lang, files, "main.asm")
	if vars != "" {
		h.waitFor("the variables (vars.res set, vars.busy false)", func() bool { return h.s.vars.res != nil && !h.s.vars.busy })
	}
	return h
}

// A reload asked while a read runs is not lost: that read may have started
// before vars.toml appeared.
func TestVarsReloadWhileBusyReadsAgain(t *testing.T) {
	h := varsHarness(t, "en", uiVars)
	v := &h.s.vars
	v.busy, v.again = true, false
	h.s.varsReload(false)
	if !v.again {
		t.Fatal("a reload asked during a read was dropped")
	}
	v.busy, v.again = false, false
}

func TestVarsCommandsAndReasons(t *testing.T) {
	h := newHarness(t, "", nil)
	for _, c := range ide.VarsCommands {
		if on, _ := h.s.cmdState(c); on {
			t.Errorf("%s enabled without a project", c)
		}
		if why := h.s.specificReason(c); why != "Open a project first." {
			t.Errorf("%s: reason %q", c, why)
		}
	}
	h = varsHarness(t, "en", "")
	if on, _ := h.s.cmdState(ide.CmdViewVarsMap); !on {
		t.Error("the view is disabled in a project")
	}
	if on, _ := h.s.cmdState(ide.CmdProjectAllocateVars); on {
		t.Error("allocate enabled without vars.toml")
	}
	if why := h.s.specificReason(ide.CmdProjectAllocateVars); !strings.Contains(why, "Create it first") {
		t.Errorf("reason %q", why)
	}
	// The empty state explains and offers the command.
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	h.s.runCommand(ide.CmdViewVarsMap)
	h.frame()
	h.frame()
	if !strings.Contains(strings.Join(drawn, "\n"), "Declare the variables") || !strings.Contains(strings.Join(drawn, "\n"), "Create vars.toml") {
		t.Fatalf("empty state: %q", drawn)
	}
	h.s.runCommand(ide.CmdProjectNewVarsFile)
	h.waitFor("the new file (vars.res.Layout set)", func() bool { return h.s.vars.res != nil && h.s.vars.res.Layout != nil })
	root := h.s.ws.Project.Root
	if b, err := os.ReadFile(filepath.Join(root, "vars.toml")); err != nil || !strings.Contains(string(b), "[[vars]]") {
		t.Fatalf("%v %s", err, b)
	}
	if on, _ := h.s.cmdState(ide.CmdProjectNewVarsFile); on {
		t.Error("create enabled when the file exists")
	}
	if why := h.s.specificReason(ide.CmdProjectNewVarsFile); !strings.Contains(why, "exists already") {
		t.Errorf("reason %q", why)
	}
	if len(h.s.vars.probs) != 0 {
		t.Errorf("the example has problems: %+v", h.s.vars.probs)
	}
	if len(h.s.vars.res.Layout.Vars) != 3 {
		t.Errorf("example vars %d", len(h.s.vars.res.Layout.Vars))
	}
}

func TestVarsMapGridHoverAndJump(t *testing.T) {
	h := varsHarness(t, "en", uiVars)
	h.s.runCommand(ide.CmdViewVarsMap)
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	h.frame()
	h.frame()
	v := &h.s.vars
	l := v.res.Layout
	if !v.visible || v.geo.cell <= 0 || v.geo.grid.Dx() != 16*v.geo.cell {
		t.Fatalf("grid %+v", v.geo)
	}
	// src at $02-$03, lives fixed at $A0 (KERNAL clash: a warning).
	if l.Vars[0].Addr != 2 || l.Vars[1].Addr != 0xA0 {
		t.Fatalf("%+v", l.Vars)
	}
	var warn *problems.Problem
	for i := range v.probs {
		if v.probs[i].Key == varalloc.KeyClash {
			warn = &v.probs[i]
		}
	}
	if warn == nil || warn.File != "vars.toml" || warn.Line != 7 || warn.Severity != toolchain.Warning {
		t.Fatalf("clash problem %+v", v.probs)
	}
	if msg := h.s.problemMessage(*warn); !strings.Contains(msg, "KERNAL") || !strings.Contains(msg, "TIME") || !strings.Contains(msg, "jiffy") && !strings.Contains(strings.ToLower(msg), "clock") {
		t.Errorf("clash message %q", msg)
	}
	found := false
	for i := 0; i < h.s.probs.Len(); i++ {
		if h.s.probs.At(i).Key == varalloc.KeyClash {
			found = true
		}
	}
	if !found {
		t.Error("the problem is not in the Problems panel")
	}
	// Cell geometry and the hover text.
	g := &v.geo
	at := func(a int) image.Point {
		return image.Pt(g.grid.Min.X+(a%16)*g.cell+1, g.grid.Min.Y+(a/16)*g.cell+1)
	}
	for _, a := range []int{0, 2, 0xA0, 0xFF} {
		if g.cellAt(at(a)) != a {
			t.Errorf("cellAt(%02X) = %d", a, g.cellAt(at(a)))
		}
	}
	if g.cellAt(image.Pt(-1, -1)) != -1 {
		t.Error("cell outside the grid")
	}
	drawn = nil
	v.hover, g.hoverOn, g.hoverAt = 0xA0, true, at(0xA0)
	h.frame()
	all := strings.Join(drawn, "\n")
	for _, w := range []string{"$A0 TIME", "lives, 1 byte, group game", "KERNAL"} {
		if !strings.Contains(all, w) {
			t.Errorf("hover lacks %q in\n%s", w, all)
		}
	}
	drawn = nil
	v.hover, g.hoverAt = 2, at(2)
	h.frame()
	if all = strings.Join(drawn, "\n"); !strings.Contains(all, "src, 2 bytes, group game") {
		t.Errorf("hover over a variable: %s", all)
	}
	// The list: a click on a row opens its declaration.
	if len(g.tip) != 2 || !strings.HasPrefix(g.tip[1], "lives") {
		t.Fatalf("rows %q", g.tip)
	}
	v.jump = 1
	h.frame()
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(cur.od.doc.Path, "vars.toml") {
		t.Fatalf("shown %v", cur)
	}
	if line, _ := cur.ed.Caret(); line != 6 {
		t.Errorf("caret on line %d, want the declaration of lives", line+1)
	}
	if v.geo.rowAt(image.Pt(g.list.Min.X+1, g.list.Min.Y+g.rowH+1), 0) != 1 {
		t.Error("rowAt")
	}
}

func TestVarsAllocateWritesAndReports(t *testing.T) {
	h := varsHarness(t, "en", "[[vars]]\nname = \"a1\"\nkind = \"zp\"\n")
	h.s.runCommand(ide.CmdProjectAllocateVars)
	h.waitFor("the report", func() bool { return strings.Contains(h.s.status, "Include files written") })
	inc := filepath.Join(h.s.ws.Project.Root, "build", "gen", "vars.inc")
	b, err := os.ReadFile(inc)
	if err != nil || !strings.Contains(string(b), "a1 = $02") {
		t.Fatalf("%v %s", err, b)
	}
	h.s.runCommand(ide.CmdProjectAllocateVars)
	h.waitFor("the second report", func() bool { return strings.Contains(h.s.status, "up to date") })
}

func TestVarsMistakesReachTheProblemsPanel(t *testing.T) {
	h := varsHarness(t, "en", "colour = 1\n[[vars]]\nname = \"x y\"\nkind = \"zp\"\n")
	h.waitFor("the problems", func() bool { return len(h.s.vars.probs) == 2 })
	got := map[string]int{}
	for _, p := range h.s.vars.probs {
		got[p.Key] = p.Line
		if p.File != "vars.toml" || p.Severity != toolchain.Error {
			t.Errorf("%+v", p)
		}
		if msg := h.s.problemMessage(p); msg == "" || strings.HasPrefix(msg, "var_") {
			t.Errorf("message %q", msg)
		}
	}
	if got[varalloc.KeyUnknownKey] != 1 || got[varalloc.KeyBadName] != 3 {
		t.Fatalf("%v", got)
	}
	h.s.runCommand(ide.CmdViewVarsMap)
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	h.frame()
	if !strings.Contains(strings.Join(drawn, "\n"), "has mistakes") {
		t.Fatalf("%q", drawn)
	}
}

func TestVarsMessagesInBothLocales(t *testing.T) {
	keys := []string{"var_toml", "var_too_big", "var_too_many", "var_unknown_key", "var_forbidden_key", "var_bad_value", "var_missing",
		"var_bad_name", "var_dup_name", "var_bad_type", "var_size_conflict", "var_bad_kind", "var_zp_range", "var_ram_in_zp",
		"var_ram_no_range", "var_ram_outside", "var_addr_end", "var_overlap", "var_clash", "var_cpu_port", "var_zp_full",
		"var_ram_full", "var_machine", "var_group_unused", "var_no_dialect", "var_path", "var_foreign", "var_write", "var_read"}
	for _, lang := range []string{"en", "pl"} {
		h := varsHarness(t, lang, uiVars)
		for _, k := range keys {
			d := problems.Problem{Tool: varalloc.Tool, Key: k, Arg: toolchain.PackArgs([]string{"a", "$A0", "KERNAL", "TIME"})}
			msg, ok := h.s.varsMessage(d)
			if !ok || msg == "" || msg == k || strings.Contains(msg, "{{") {
				t.Errorf("%s %s: %q", lang, k, msg)
			}
		}
	}
}

func TestVarsMapBothLocalesAndNarrow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600, 1100} {
			h := varsHarness(t, lang, uiVars)
			h.size = image.Pt(w, 640)
			var drawn []string
			textSpy = func(x string) { drawn = append(drawn, x) }
			h.s.runCommand(ide.CmdViewVarsMap)
			h.frame()
			h.frame()
			textSpy = nil
			for _, d := range drawn {
				if strings.HasPrefix(d, "vars_") || strings.HasPrefix(d, "why_vars") || strings.HasPrefix(d, "var_") {
					t.Fatalf("raw key drawn: %q", d)
				}
			}
			g := h.s.vars.geo
			if g.grid.Min.X < 0 || g.grid.Max.X > w || g.list.Max.X > w || g.list.Dx() <= 0 || g.list.Dy() < g.rowH {
				t.Errorf("%s %d: grid %v list %v", lang, w, g.grid, g.list)
			}
			if g.grid.Max.Y > g.size.Y {
				t.Errorf("%s %d: grid leaves the panel: %v in %v", lang, w, g.grid, g.size)
			}
			h.press(key.NameEscape, 0)
			if h.s.vars.visible {
				t.Error("Escape did not close the panel")
			}
		}
	}
}

// "1 byte", "2 bytes" in English; Polish has bajt, bajty and bajtów, also in
// the texts that carry a byte count (ux-principles 2.2).
func TestBytesTextPlurals(t *testing.T) {
	want := map[string]map[int]string{
		"en": {0: "0 bytes", 1: "1 byte", 2: "2 bytes", 5: "5 bytes"},
		"pl": {0: "0 bajtów", 1: "1 bajt", 2: "2 bajty", 3: "3 bajty", 5: "5 bajtów", 12: "12 bajtów", 22: "22 bajty"},
	}
	for lang, m := range want {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h := &harness{s: &state{tr: tr}}
		for n, w := range m {
			if got := h.s.bytesText(n); got != w {
				t.Errorf("%s %d: %q, want %q", lang, n, got, w)
			}
		}
		for _, key := range []string{"vars_cell_var", "routines_zp_bad", "routines_zp_use"} {
			got := h.s.tr.TF(key, map[string]any{"Name": "x", "Bytes": h.s.bytesText(2), "Group": "g", "Range": "$FB-$FC", "Default": "$FB", "Note": "n"})
			if strings.Contains(got, "<no value>") || strings.Contains(got, "{{") || strings.Contains(got, "Size") {
				t.Errorf("%s %s: %q", lang, key, got)
			}
			if lang == "pl" && strings.Contains(got, "2 bajtów") {
				t.Errorf("pl %s: %q", key, got)
			}
		}
	}
}

// The grid's colours are explained under it at every width, in both
// languages, and the legend stays inside the panel.
func TestVarsMapLegend(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600, 1280} {
			h := varsHarness(t, lang, uiVars)
			h.size = image.Pt(w, 760)
			var drawn []string
			textSpy = func(x string) { drawn = append(drawn, x) }
			h.s.runCommand(ide.CmdViewVarsMap)
			h.frame()
			h.frame()
			textSpy = nil
			all := strings.Join(drawn, "\n")
			for _, k := range []string{"vars_legend_free", "vars_legend_cpu", "vars_legend_kernal", "vars_legend_basic"} {
				txt := h.s.tr.T(k)
				if txt == k || !strings.Contains(all, txt) {
					t.Errorf("%s %d: legend entry %q (%q) is not drawn", lang, w, k, txt)
				}
			}
			if !strings.Contains(all, "game") {
				t.Errorf("%s %d: the group of the variables is not in the legend", lang, w)
			}
			g := &h.s.vars.geo
			if g.grid.Dy() < 16*4 {
				t.Errorf("%s %d: the grid shrank to %v", lang, w, g.grid)
			}
		}
	}
}

// The legend names each group of variables in use with the colour the grid
// gives its cells (A13-P6): "game" is not blue in the legend and green in
// the grid.
func TestVarsLegendSwatchMatchesGrid(t *testing.T) {
	for _, th := range []string{"pagezero-light", "pagezero-dark"} {
		h := varsHarness(t, "en", uiVars)
		uxTheme(h, th)
		h.s.runCommand(ide.CmdViewVarsMap)
		h.frame()
		l := h.s.vars.res.Layout
		cell := h.s.varsCellColour(l, int(l.Vars[0].Addr))
		var found bool
		for _, e := range h.s.varsLegendEntries(l) {
			if e.txt == "game" {
				found = true
				if e.col != cell {
					t.Errorf("%s: swatch %v, grid %v", th, e.col, cell)
				}
			}
		}
		if !found {
			t.Errorf("%s: no swatch for the group game", th)
		}
	}
}

// A click on a variable selects it; a double click (or Enter) opens its
// declaration (B34-R1).
func TestVarsClickSelectsDoubleClickJumps(t *testing.T) {
	h := varsHarness(t, "en", uiVars)
	h.s.runCommand(ide.CmdViewVarsMap)
	h.frame()
	h.frame()
	v := &h.s.vars
	now := time.Now()
	v.hoverRow, v.hover, v.sel, v.jump = 1, -1, -1, -1
	h.s.varsClick(now)
	if v.sel != 1 || v.jump != -1 {
		t.Fatalf("a single click: sel %d, jump %d", v.sel, v.jump)
	}
	h.s.varsClick(now.Add(100 * time.Millisecond))
	if v.jump != 1 {
		t.Fatalf("a double click did not jump: %d", v.jump)
	}
	v.jump = -1
	h.s.varsClick(now.Add(time.Second))
	h.s.varsClick(now.Add(2 * time.Second))
	if v.jump != -1 {
		t.Fatalf("two slow clicks jumped: %d", v.jump)
	}
	h.press(key.NameReturn, 0)
}
