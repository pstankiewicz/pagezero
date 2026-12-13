package ui

import (
	"testing"

	"pagezero/internal/guide"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// Open Recent... lists the recent folders and files in the palette box.
func TestOpenRecentInThePalette(t *testing.T) {
	h := findHarness(t, nil)
	h.s.sess.RecentFolders = []string{"/tmp/alpha", "/tmp/beta"}
	h.s.sess.RecentFiles = []string{"/tmp/x.asm"}
	h.s.runCommand(ide.CmdFileOpenRecent)
	p := &h.s.pal
	if !p.open || p.mode != palRefs || len(p.items) != 3 {
		t.Fatalf("open %v mode %v items %d", p.open, p.mode, len(p.items))
	}
	if p.items[0].folder != "/tmp/alpha" || p.items[2].abs != "/tmp/x.asm" {
		t.Fatalf("items %+v", p.items)
	}
	p.ed.SetText("bet")
	h.s.refilter()
	if len(p.items) != 1 || p.items[0].folder != "/tmp/beta" {
		t.Fatalf("filtered %+v", p.items)
	}
	// Nothing recent: a status line, no empty list.
	h.s.closePalette()
	h.s.sess.RecentFolders, h.s.sess.RecentFiles = nil, nil
	h.s.runCommand(ide.CmdFileOpenRecent)
	if h.s.pal.open || h.s.status == "" {
		t.Fatalf("open %v status %q", h.s.pal.open, h.s.status)
	}
}

func TestTrustNeededByProject(t *testing.T) {
	mk := func(lang project.Language, asm string) *project.Project {
		return &project.Project{Targets: []project.Target{{Language: lang, Assembler: asm}}}
	}
	for _, c := range []struct {
		p    *project.Project
		want string
	}{
		{nil, ""},
		{mk(project.LangASM, "acme"), ""},
		{mk(project.LangASM, "kickass"), "Kick Assembler"},
		{mk(project.LangTrse, "auto"), "TRSE"},
		{mk(project.LangC, "auto"), "C"},
		{mk(project.LangProg8, "auto"), "Prog8"},
	} {
		if got := trustNeeded(c.p); got != c.want {
			t.Errorf("%v: %q, want %q", c.p, got, c.want)
		}
	}
}

// An opened folder whose project runs programs gets a toast with Trust folder;
// a trusted folder or a plain project gets none.
func TestTrustAskedAtFolderOpen(t *testing.T) {
	h := findHarness(t, nil)
	dir := t.TempDir()
	h.s.cfg = &ide.UserConfig{Dir: t.TempDir()}
	ws := ide.Workspace{Project: &project.Project{Targets: []project.Target{{Assembler: "kickass"}}}}
	h.s.askTrustAtOpen(dir, ws)
	n := h.s.toastByKey("trust-open")
	if n == nil || len(n.acts) != 2 || n.acts[0].label != "Trust folder" {
		t.Fatalf("toast %+v", n)
	}
	h.s.dropToastKey("trust-open")
	h.s.askTrustAtOpen(dir, ide.Workspace{Project: &project.Project{Targets: []project.Target{{Assembler: "acme"}}}})
	if h.s.toastByKey("trust-open") != nil {
		t.Fatal("asked for a project that needs nothing")
	}
}

// Hint toasts carry the button of their step; Next Step shows the next one
// whatever is hidden.
func TestHintActionsAndNextStep(t *testing.T) {
	h := findHarness(t, nil)
	for id, want := range map[string]string{
		guide.NextProject: h.s.cmdTitle(ide.CmdFileNewProject),
		guide.NextBuild:   h.s.cmdTitle(ide.CmdBuild),
		guide.NextRun:     h.s.cmdTitle(ide.CmdRun),
		guide.NextDebug:   h.s.cmdTitle(ide.CmdDebug),
		guide.BuildError:  "Show Problems",
	} {
		if l, act := h.s.hintAction(id); l != want || act == nil {
			t.Errorf("%s: %q", id, l)
		}
	}
	if l, _ := h.s.hintAction(guide.NextCode); l != "" {
		t.Errorf("code hint has a button %q", l)
	}
	h.s.guideInit().Never(guide.NextBuild)
	h.s.guideInit().Enabled = false
	h.s.runCommand(ide.CmdHelpNextStep)
	n := h.s.toastByKey("nextstep")
	if n == nil || n.text == "" {
		t.Fatal("no next step toast")
	}
}
