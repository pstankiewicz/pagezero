package ui

import (
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// Open Recent in the palette, and the question about trust when a folder is
// opened.

// openRecentList shows the recent folders and files as a list of the palette
// (File > Open Recent..., or "Open Recent" in the command palette): type to
// filter, Enter to open. A folder replaces the project.
func (s *state) openRecentList() {
	var items []palItem
	for _, p := range s.sess.RecentFolders {
		items = append(items, palItem{title: p, cat: s.tr.T("recent_folder"), folder: p, enabled: true})
	}
	for _, p := range s.sess.RecentFiles {
		items = append(items, palItem{title: p, cat: s.tr.T("recent_file"), abs: p, enabled: true})
	}
	if len(items) == 0 {
		s.status = s.tr.T("menu_no_recent")
		return
	}
	s.openRefs(s.tr.T("recent_hint"), items)
}

// trustNeeded names what in a project runs programs of the project and so
// wants the folder trusted ("" for nothing): KickAssembler (it loads Java
// plugins), TRSE (its @execute directive) and the C and Prog8 compilers
// that the 6502 panel starts as you type.
func trustNeeded(p *project.Project) string {
	if p == nil {
		return ""
	}
	for i := range p.Targets {
		t := &p.Targets[i]
		switch {
		case t.Assembler == "kickass":
			return "Kick Assembler"
		case t.Language == project.LangTrse:
			return "TRSE"
		case t.Language == project.LangC:
			return "C"
		case t.Language == project.LangProg8:
			return "Prog8"
		}
	}
	return ""
}

// askTrustAtOpen offers to trust the folder the user just opened when its
// project needs it and it is not trusted yet. It is a toast, not a modal: the
// folder opens as usual and the answer can wait ("Not now" asks nothing
// more until the folder is opened again).
func (s *state) askTrustAtOpen(dir string, ws ide.Workspace) {
	need := trustNeeded(ws.Project)
	if need == "" || s.cfg == nil || s.trustedBy(dir) != "" {
		return
	}
	s.notify(notice{kind: toastInfo, key: "trust-open", sticky: true,
		text: s.tr.TF("trust_open", map[string]any{"What": need}),
		acts: []toastAct{
			{label: s.tr.T("trust_open_yes"), primary: true, act: func() { s.applyTrust(dir, true) }},
			{label: s.tr.T("trust_open_no"), act: func() {}},
		}})
}
