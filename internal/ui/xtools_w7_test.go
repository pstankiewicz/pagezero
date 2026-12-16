package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/extools"
	"pagezero/internal/ide"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

func rowTools(x *xtUI) (heads []string, ids []string) {
	for _, r := range x.rows {
		if r.tool < 0 {
			heads = append(heads, r.head)
		} else {
			ids = append(ids, x.tools[r.tool].ID)
		}
	}
	return
}

// The filter keeps the tools whose name, ID or program matches, in any case.
func TestToolsFilter(t *testing.T) {
	s, _ := testToolsState(t)
	s.openTools("")
	x := &s.xt
	_, all := rowTools(x)
	if len(all) != len(extools.All()) {
		t.Fatalf("%d rows for %d tools", len(all), len(extools.All()))
	}
	x.filter.SetText("  VICE ")
	x.rebuildRows(nil)
	_, ids := rowTools(x)
	if len(ids) == 0 || len(ids) >= len(all) {
		t.Fatalf("filtered to %d of %d", len(ids), len(all))
	}
	for _, id := range ids {
		tl, _ := extools.ByID(id)
		if !strings.Contains(strings.ToLower(tl.Name+tl.ID+tl.Program), "vice") {
			t.Errorf("%s does not match", id)
		}
	}
	if tl, ok := x.selected(); !ok || !strings.Contains(strings.ToLower(tl.Name+tl.ID), "vice") {
		t.Errorf("the selection %q is hidden by the filter", tl.ID)
	}
	x.filter.SetText("zzzz-nothing")
	x.rebuildRows(nil)
	if len(x.rows) != 0 {
		t.Errorf("%d rows for a filter that matches nothing", len(x.rows))
	}
	x.filter.SetText("")
	x.rebuildRows(nil)
	if _, ids := rowTools(x); len(ids) != len(all) {
		t.Errorf("clearing the filter left %d rows", len(ids))
	}
}

// What the targets need goes first, under its own title.
func TestToolsRequiredGroup(t *testing.T) {
	p := &project.Project{Machine: "c64", Targets: []project.Target{
		{Name: "a", Language: project.LangASM, Assembler: "kickass"},
		{Name: "b", Language: project.LangC, Compiler: "cc65", Pack: "exomizer"},
	}}
	got := requiredTools(p)
	want := map[string]bool{"vice_c64": true, "kickass": true, "java": true, "cc65": true, "ca65": true, "ld65": true, "exomizer": true}
	if len(got) != len(want) {
		t.Fatalf("required %v", got)
	}
	for _, id := range got {
		if !want[id] {
			t.Errorf("unexpected %s", id)
		}
	}
	if requiredTools(nil) != nil {
		t.Error("a window without a project requires tools")
	}
	if g := requiredTools(&project.Project{Machine: "vic20"}); len(g) != 1 || g[0] != "vice_vic20" {
		t.Errorf("vic20: %v", g)
	}

	s, _ := testToolsState(t)
	s.openTools("")
	s.xt.rebuildRows(got)
	heads, ids := rowTools(&s.xt)
	if len(heads) != 2 || heads[0] != "xt_group_required" || s.xt.rows[0].tool != -1 {
		t.Fatalf("titles %v", heads)
	}
	for i, id := range ids[:len(want)] {
		if !want[id] {
			t.Errorf("row %d is %s, not a required tool", i, id)
		}
	}
	if len(ids) != len(extools.All()) {
		t.Errorf("%d tools listed, a tool is shown twice or lost", len(ids))
	}
	// The selection steps over the titles.
	s.xt.sel = s.xt.rows[1].tool
	s.xt.move(-1)
	if s.xt.rows[s.xt.rowOf(s.xt.sel)].tool != s.xt.sel {
		t.Error("selection lost")
	}
	// The window draws with the groups, in a small window too.
	h := newHarness(t, "", nil)
	h.s.xt.check = s.xt.check
	h.s.openTools("")
	h.s.xt.rebuildRows(got)
	h.frame()
	h.size = image.Pt(700, 640)
	h.frame()
	h.size = image.Pt(400, 300)
	h.frame()
}

func TestToolsFilterKeyboard(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.xtInit()
	s.xt.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State { return extools.State{Tool: tl} }
	s.openTools("")
	h.frame()
	h.frame()
	h.typeText("dasm")
	h.frame()
	_, ids := rowTools(&s.xt)
	if len(ids) != 1 || ids[0] != "dasm" {
		t.Fatalf("typing into the filter gave %v", ids)
	}
	h.press(key.NameEscape, 0)
	if s.xt.open {
		t.Error("Escape did not close the window")
	}
}

func TestToolsCheckPath(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "acme")
	if err := os.WriteFile(prog, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		prog += ".exe"
		_ = os.Rename(filepath.Join(dir, "acme"), prog)
	}
	plain := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(plain, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	jar := filepath.Join(dir, "KickAss.jar")
	if err := os.WriteFile(jar, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	acme, _ := extools.ByID("acme")
	kick, _ := extools.ByID("kickass")
	hvsc, _ := extools.ByID("hvsc")
	for _, c := range []struct {
		tl   extools.Tool
		in   string
		want string // "" accepted, else the message ID
	}{
		{acme, prog, ""},
		{acme, `"` + prog + `"`, ""},
		{acme, "", "xt_path_empty"},
		{acme, filepath.Join(dir, "none"), "xt_path_missing"},
		{acme, dir, "xt_path_not_file"},
		{acme, "relative/acme", "xt_path_relative"},
		{acme, "bad\x00path", "xt_path_invalid"},
		{acme, strings.Repeat("a", 5000), "xt_path_invalid"},
		{kick, jar, ""},
		{kick, plain, "xt_path_not_jar"},
		{hvsc, dir, ""},
		{hvsc, plain, "xt_path_not_dir"},
	} {
		got, key, _ := xtCheckPath(c.tl, c.in)
		if key != c.want || (key == "" && got == "") {
			t.Errorf("%s %q: got %q (%q), want %q", c.tl.ID, c.in, key, got, c.want)
		}
	}
	if runtime.GOOS != "windows" {
		if _, key, _ := xtCheckPath(acme, plain); key != "xt_path_not_exec" {
			t.Errorf("a non-executable file: %q", key)
		}
	}
}

// A typed path is saved as the setting; a bad one is refused with a note.
func TestToolsTypedPathSaved(t *testing.T) {
	s, cfgPath := testToolsState(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "acme")
	if runtime.GOOS == "windows" {
		prog += ".exe"
	}
	if err := os.WriteFile(prog, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.openTools("acme")
	tl, _ := s.xt.selected()
	s.xtUsePath(tl, filepath.Join(dir, "missing"))
	s.pumpBg(func() bool { return s.xt.note != "" })
	if !strings.Contains(s.xt.note, "does not exist") {
		t.Errorf("note %q", s.xt.note)
	}
	if set, _, err := settings.Load(cfgPath); err == nil && set.Tools.Acme != "" {
		t.Errorf("a bad path was saved: %q", set.Tools.Acme)
	}
	s.xtUsePath(tl, prog)
	s.pumpBg(func() bool { return s.xt.pathFor == "" && s.xt.note != "" || s.userSettings().Tools.Acme == prog })
	s.flushSettings()
	set, _, err := settings.Load(cfgPath)
	if err != nil || set.Tools.Acme != prog {
		t.Errorf("acme %q (%v), want %q", set.Tools.Acme, err, prog)
	}
}

// The job that failed for want of any tool starts again when that tool is
// found, not only for VICE; another tool's check does not start it.
func TestToolsResumeForAnyTool(t *testing.T) {
	root := demoProject(t)
	h := startHarness(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}, Path: root})
	s := h.s
	s.xtInit()
	acmeOK := false
	s.xt.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State {
		if tl.ID == "acme" && acmeOK {
			return extools.State{Tool: tl, Status: extools.Found, Path: "/x/acme"}
		}
		return extools.State{Tool: tl, Status: extools.Missing}
	}
	h.waitLoaded()
	s.xt.missing = "acme"
	s.lastJob = jobRebuild
	seq := s.ctl.Status().Seq
	s.xtRunFailed()
	if !s.xt.retry.on || s.xt.retry.tool != "acme" || s.xt.retry.kind != jobRebuild {
		t.Fatalf("retry %+v", s.xt.retry)
	}
	s.openTools("acme")
	waitXT(t, s, func() bool { return s.xt.pending == 0 })
	if !s.xt.retry.on {
		t.Fatal("the job started without the tool")
	}
	acmeOK = true
	s.xtRecheck()
	h.waitFor("the job to start again", func() bool { return !s.xt.retry.on && s.ctl.Status().Seq > seq })
	if s.xt.open {
		t.Error("the Tools window stays open over the job")
	}
	// The job writes into the project; let it finish before the temp
	// folder is removed.
	h.waitFor("the job to end", func() bool { return !s.ctl.Status().Busy && !s.ctl.Status().Running })
}

// Closing the window with the tool still missing drops the waiting job.
func TestToolsCloseCancelsWaitingJob(t *testing.T) {
	s, _ := testToolsState(t)
	s.openTools("acme")
	s.xt.missing = "acme"
	s.lastJob = jobBuild
	s.xtRunFailed()
	s.closeTools()
	if s.xt.retry.on || !strings.Contains(s.status, "ACME") {
		t.Errorf("retry %v, status %q", s.xt.retry.on, s.status)
	}
}

// The bar's button installs VICE through the package manager when there is
// one, and opens the Tools window when there is none.
func TestViceBarInstallsDirectly(t *testing.T) {
	h := startHarness(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}})
	s := h.s
	x := s.xtInit()
	x.goos = "darwin"
	x.runner.GOOS = "darwin"
	x.check = func(_ context.Context, tl extools.Tool, _ extools.Env) extools.State { return extools.State{Tool: tl} }
	x.runner.Resolve = func(string) (string, error) { return "/opt/homebrew/bin/brew", nil }
	s.viceChecked(extools.State{Status: extools.Missing})
	if !s.vb.hasDirect || s.vb.direct.Method != extools.Brew {
		t.Fatalf("direct install %+v", s.vb)
	}
	s.viceBarAct()
	if !x.open || s.modal == nil || !strings.Contains(s.modal.msg, "brew install") {
		t.Fatalf("open %v, modal %+v", x.open, s.modal)
	}
	s.modal = nil
	x.open = false

	x.runner.Resolve = func(string) (string, error) { return "", os.ErrNotExist }
	s.viceChecked(extools.State{Status: extools.Missing})
	if s.vb.hasDirect {
		t.Fatal("direct install without a package manager")
	}
	s.viceBarAct()
	if !x.open || s.modal != nil {
		t.Errorf("open %v, modal %v", x.open, s.modal)
	}
	if tl, _ := x.selected(); tl.ID != viceToolID {
		t.Errorf("selected %s", tl.ID)
	}
}

// The ROM row is a phrase, so it is named in the UI's language; a product
// name stays as it is.
func TestToolNameIsLocalised(t *testing.T) {
	h := newUXBarRig(t, "pl")
	rom, _ := extools.ByID("vice_roms")
	if got := h.s.toolName(rom); got == rom.Name || !strings.Contains(got, "VICE") {
		t.Errorf("vice_roms name %q", got)
	}
	acme, _ := extools.ByID("acme")
	if got := h.s.toolName(acme); got != "ACME" {
		t.Errorf("acme name %q", got)
	}
}

// A new check keeps the last result on the row until it is replaced.
func TestToolsRecheckKeepsLastResult(t *testing.T) {
	s, _ := testToolsState(t)
	s.openTools("")
	x := &s.xt
	x.states["acme"] = extools.State{Status: extools.Found, Version: "0.97"}
	s.xtRecheck()
	if _, ok := x.states["acme"]; !ok {
		t.Error("the last result was dropped by a new check")
	}
}
