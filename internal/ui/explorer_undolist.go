package ui

import "pagezero/internal/ide"

// undoDeleteItems lists the remembered deletes, newest first, for the
// submenu Edit > Undo Delete > ...: each puts that item back.
func (s *state) undoDeleteItems() []menuItem {
	var out []menuItem
	for i := len(s.trashStack) - 1; i >= 0; i-- {
		e := s.trashStack[i]
		out = append(out, menuItem{label: s.undoDeleteLabel(e), act: func() { s.undoDelete(e) }})
	}
	return out
}

// undoDeleteLabel is the name of the deleted item and, inside a folder of the
// project, that folder ("main.asm (src/lib)"), so two deletes of the same name
// can be told apart.
func (s *state) undoDeleteLabel(e *trashEntry) string {
	if s.exp.root == nil || e.dir == "" || len(e.dirs) > 1 { // several folders: none fits
		return e.name
	}
	rel := ide.RelSlash(s.exp.root.path, e.dir)
	if rel == "" || rel == "." {
		return e.name
	}
	return e.name + " (" + rel + ")"
}
