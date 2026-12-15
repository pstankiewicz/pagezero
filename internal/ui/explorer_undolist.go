package ui

// undoDeleteItems lists the remembered deletes, newest first, for the
// submenu Edit > Undo Delete > ...: each puts that item back.
func (s *state) undoDeleteItems() []menuItem {
	var out []menuItem
	for i := len(s.trashStack) - 1; i >= 0; i-- {
		e := s.trashStack[i]
		out = append(out, menuItem{label: e.name, act: func() { s.undoDelete(e) }})
	}
	return out
}
