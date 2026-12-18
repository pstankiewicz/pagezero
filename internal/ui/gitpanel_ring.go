package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
)

// gitRingKeys handles the keys of the stops of the Changes tab that are not
// the list: the message box and the Amend toggle. The ring runs list, message
// box, Amend, list; Shift+Tab goes the other way and Escape goes back to the
// list, keeping the typed message (B32-P1, B32-P2).
func (s *state) gitRingKeys(gtx layout.Context) {
	gp := &s.gp
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &gp.msg, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &gp.msg, Name: key.NameEscape},
			key.Filter{Focus: &gp.amendTag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &gp.amendTag, Name: key.NameEscape},
			key.Filter{Focus: &gp.amendTag, Name: key.NameSpace},
			key.Filter{Focus: &gp.amendTag, Name: key.NameReturn},
			key.Filter{Focus: &gp.amendTag, Name: key.NameEnter},
			key.FocusFilter{Target: &gp.amendTag})
		if !ok {
			return
		}
		ke, isKey := ev.(key.Event)
		if !isKey || ke.State != key.Press {
			continue
		}
		back := ke.Modifiers.Contain(key.ModShift)
		inMsg := gtx.Source.Focused(&gp.msg)
		switch {
		case ke.Name == key.NameEscape:
			gp.listFocus = true
		case ke.Name == key.NameTab && inMsg && back:
			gp.listFocus = true
		case ke.Name == key.NameTab && inMsg:
			gp.amendFocus = true
		case ke.Name == key.NameTab && back:
			gp.commitFocus = true
		case ke.Name == key.NameTab:
			gp.listFocus = true
		default:
			s.gitToggleAmend()
		}
	}
}
