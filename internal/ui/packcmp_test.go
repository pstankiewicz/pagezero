package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/extools"
	"pagezero/internal/ide"
	"pagezero/internal/packcmp"
	"pagezero/internal/toolchain"
)

func newPackRig(t *testing.T, toml string) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{"pagezero.toml": toml, "a.asm": "*=$0801\n rts\n"})
	deps, _ := fakeDeps(t, true)
	h := newHarness(t, filepath.Join(root, "a.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	return h
}

func TestComparePackersState(t *testing.T) {
	h := newPackRig(t, "[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\n")
	on, why := h.s.cmdState(ide.CmdBuildComparePackers)
	if !on || why != "" {
		t.Fatalf("enabled: %v %q", on, why)
	}
	if !inMenu(h.s, "menu_build", ide.CmdBuildComparePackers) {
		t.Error("not in the Build menu")
	}
	// running: disabled, with its own reason
	h.s.pcmp.running = true
	if on, why := h.s.cmdState(ide.CmdBuildComparePackers); on || why != whyGeneric || h.s.specificReason(ide.CmdBuildComparePackers) != h.s.tr.T("pc_why_running") {
		t.Errorf("running: %v %q %q", on, why, h.s.specificReason(ide.CmdBuildComparePackers))
	}
	h.s.pcmp.running = false
	// a BASIC target has no entry point
	h2 := newPackRig(t, "[[targets]]\nname = \"main\"\nlanguage = \"basic\"\nsources = [\"a.asm\"]\n")
	if on, why := h2.s.cmdState(ide.CmdBuildComparePackers); on || why != whyGeneric || !strings.Contains(h2.s.specificReason(ide.CmdBuildComparePackers), ".prg") {
		t.Errorf("basic: %v %q", on, why)
	}
	// no project
	h2.s.ws.Project = nil
	if on, why := h2.s.cmdState(ide.CmdBuildComparePackers); on || why != whyProject {
		t.Errorf("no project: %v %q", on, why)
	}
}

func TestComparePackersTextsInBothLocales(t *testing.T) {
	h := newPackRig(t, "[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\n")
	rows := []packcmp.Row{
		{ID: "exomizer", Status: packcmp.OK, Size: 800, Percent: 80, Cycles: 40000, Frames: 2.03},
		{ID: "tscrunch", Status: packcmp.OK, Size: 850, Percent: 85, Cycles: 10000, Frames: 0.5, Differs: true},
		{ID: "dali", Status: packcmp.Missing},
		{ID: "zx0", Status: packcmp.DataOnly, Size: 700, Percent: 70},
		{ID: "x", Status: packcmp.Timeout, Size: 1, Percent: 1},
		{ID: "x", Status: packcmp.Failed, Key: "pc_err_nosys"},
		{ID: "x", Status: packcmp.Failed, Key: "pc_err_jam"},
		{ID: "x", Status: packcmp.Failed, Key: "bld_pack_no_start"},
		{ID: "x", Status: packcmp.Failed, Detail: "boom\x01 bang"},
	}
	var en []string
	for _, loc := range []string{"en", "pl"} {
		if loc == "pl" {
			h.s.disp.Do(ide.CmdViewLanguagePl)
			h.frame()
		}
		for i, r := range rows {
			m := h.s.packRowText(r)
			txt := m.prefix + m.text
			if txt == "" || strings.Contains(txt, "pc_row") || strings.Contains(txt, "{{") {
				t.Errorf("%s row %d: %q", loc, i, txt)
			}
			if loc == "en" {
				en = append(en, txt)
			} else if txt == en[i] {
				t.Errorf("row %d is not translated: %q", i, txt)
			}
		}
		if got := h.s.packRowText(rows[2]); got.text != "" || got.prefix == "" {
			t.Errorf("a missing packer must be all grey: %+v", got)
		}
		if got := h.s.packRowText(rows[8]); strings.ContainsRune(got.text, 1) {
			t.Errorf("control character kept: %q", got.text)
		}
		if h.s.cmdTitle(ide.CmdBuildComparePackers) == "" || strings.HasPrefix(h.s.cmdTitle(ide.CmdBuildComparePackers), "cmd_") {
			t.Errorf("%s: no title", loc)
		}
	}
}

func TestComparePackersUseAndUndo(t *testing.T) {
	h := newPackRig(t, "[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\n")
	toml := filepath.Join(h.s.ws.Project.Root, "pagezero.toml")
	rows := []packcmp.Row{
		{ID: "exomizer", Status: packcmp.OK, Size: 800, Percent: 80, Cycles: 40000, Frames: 2},
		{ID: "tscrunch", Status: packcmp.OK, Size: 700, Percent: 70, Cycles: 10000, Frames: 0.5},
		{ID: "dali", Status: packcmp.Missing},
		{ID: "zx0", Status: packcmp.DataOnly, Size: 600, Percent: 60},
	}
	h.s.showPackCompare("main", rows)
	m := h.s.modal
	if m == nil || len(m.rows) != 4 || len(m.opts) != 1 {
		t.Fatalf("modal: %+v", m)
	}
	// the smallest program that runs is preselected; the data-only one is not offered
	o := m.opts[0]
	if len(o.choices) != 2 || o.choices[o.sel] != "tscrunch" {
		t.Fatalf("choices %v sel %d", o.choices, o.sel)
	}
	labels := ""
	for _, b := range m.btns {
		labels += b.label + "|"
	}
	if !strings.Contains(labels, h.s.tr.T("pc_use")) || !strings.Contains(labels, h.s.tr.T("toast_open_tools")) {
		t.Errorf("buttons %s", labels)
	}
	h.s.answerModal(0) // Use this packer
	if b, _ := os.ReadFile(toml); !strings.Contains(string(b), "pack = \"tscrunch\"") {
		t.Fatalf("not written:\n%s", b)
	}
	if h.s.ws.Project.Targets[0].Pack != "tscrunch" {
		t.Error("the project was not reloaded")
	}
	n := h.s.toastByKey("packcmp-use")
	if n == nil || len(n.acts) != 1 {
		t.Fatalf("toast %+v", n)
	}
	n.acts[0].act() // Undo
	if b, _ := os.ReadFile(toml); strings.Contains(string(b), "pack") {
		t.Errorf("not undone:\n%s", b)
	}
	if h.s.ws.Project.Targets[0].Pack != "" {
		t.Error("the project was not reloaded after the undo")
	}
}

func TestComparePackersNothingInstalled(t *testing.T) {
	h := newPackRig(t, "[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\n")
	h.s.showPackCompare("main", []packcmp.Row{{ID: "exomizer", Status: packcmp.Missing}, {ID: "dali", Status: packcmp.Missing}})
	m := h.s.modal
	if m == nil || len(m.opts) != 0 || len(m.btns) != 2 {
		t.Fatalf("modal: %+v", m)
	}
}

func inMenu(s *state, title string, c ide.Command) bool {
	for _, top := range s.menu.tops {
		if top.title == s.tr.T(title) {
			return menuCmds(top.items())[c]
		}
	}
	return false
}

func TestPackersInTheToolsWindow(t *testing.T) {
	h := newPackRig(t, "[[targets]]\nname = \"main\"\nsources = [\"a.asm\"]\npack = \"dali\"\npack_start = 0xC000\n")
	got := strings.Join(requiredTools(h.s.ws.Project), ",")
	if !strings.Contains(got, "dali") || strings.Contains(got, "tscrunch") {
		t.Errorf("required: %s", got)
	}
	st := ide.Status{Kind: ide.KindBuildFailed, Diagnostics: []toolchain.Diagnostic{{Key: "bld_pack_no_tool", Arg: "tscrunch"}}}
	if id := missingTool(st); id != "tscrunch" {
		t.Errorf("missing tool %q", id)
	}
	for _, id := range []string{"tscrunch", "dali", "zx0"} {
		tl, ok := extools.ByID(id)
		if !ok || tl.Setting != extools.Setting("tools."+id) {
			t.Errorf("%s: %+v", id, tl)
		}
	}
	// only the pinned Windows release can be installed
	tl, _ := extools.ByID("tscrunch")
	if len(tl.Recipes) != 1 || tl.Recipes[0].OS != "windows" || tl.Recipes[0].SHA256 == "" {
		t.Errorf("recipes %+v", tl.Recipes)
	}
	for _, id := range []string{"dali", "zx0"} {
		if tl, _ := extools.ByID(id); len(tl.Recipes) != 0 {
			t.Errorf("%s must be locate only", id)
		}
	}
}
