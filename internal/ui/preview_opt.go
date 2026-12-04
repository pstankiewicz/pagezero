package ui

import (
	"image"

	"pagezero/internal/preview"
)

// The optimisation level of the 6502 panel of a C file. The panel starts
// with the `optimize` of the target that owns the file; the button of the
// header steps through the levels, and each tab keeps its own choice
// (openDoc.prevOpt). The choice is the panel's: it is never written to the
// project and the build does not use it.

// previewOptLevels are the levels the panel offers, in the order the button
// steps through them: the names of project.Optimizations.
var previewOptLevels = []string{"default", "none", "size", "speed"}

// previewOptOf is the level a document's panel builds with: its own choice,
// else the target's.
func (s *state) previewOptOf(od *openDoc) string {
	if od == nil {
		return "default"
	}
	return preview.OptimizeName(s.previewOptions(od, s.previewEntry(od))["optimize"])
}

// previewSetOpt gives a document's panel an optimisation level. A name that
// is not one of the levels is refused (false) and changes nothing.
func (s *state) previewSetOpt(od *openDoc, level string) bool {
	if od == nil {
		return false
	}
	for _, l := range previewOptLevels {
		if l == level {
			od.prevOpt = level
			return true
		}
	}
	return false
}

// previewOptLabel is the translated name of a level.
func (s *state) previewOptLabel(level string) string {
	switch level {
	case "none":
		return s.tr.T("preview_opt_none")
	case "size":
		return s.tr.T("preview_opt_size")
	case "speed":
		return s.tr.T("preview_opt_speed")
	}
	return s.tr.T("preview_opt_default")
}

// previewOptItems are the rows of the menu of levels: the one in use has a
// check mark. Choosing a row sets the level of the tab the menu was opened
// for and builds again.
func (s *state) previewOptItems(od *openDoc) []menuItem {
	cur := s.previewOptOf(od)
	items := make([]menuItem, 0, len(previewOptLevels))
	for _, l := range previewOptLevels {
		mark := "   "
		if l == cur {
			mark = "✓ "
		}
		items = append(items, menuItem{label: mark + s.previewOptLabel(l), act: func() {
			if s.previewSetOpt(od, l) && od == s.cur {
				s.previewRefresh()
			}
		}})
	}
	return items
}

// previewOptMenu opens the menu of levels under the button of the panel
// (the command View > 6502 Preview Optimisation and a click on the button),
// with the level in use selected. The menu is the menu bar's: arrows, Home,
// End, Enter and Escape work, and a click outside closes it.
func (s *state) previewOptMenu() {
	od := s.cur
	if od == nil || !s.prev.visible || !previewIsC(s.previewEntry(od)) {
		return
	}
	p := &s.prev
	at := image.Pt(s.mainOrg.X+pad8, p.winY+p.rowH)
	for _, b := range p.btns {
		if b.id == btnOpt {
			at.X = s.mainOrg.X + b.x0
		}
	}
	s.openContext(s.previewOptItems(od), at)
	cur := s.previewOptOf(od)
	for i, l := range previewOptLevels {
		if l == cur {
			s.menu.pop.sel = i
		}
	}
}

// pad8 is the left margin of the panel's header, in pixels at 1x.
const pad8 = 8
