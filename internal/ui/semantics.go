package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// Accessibility semantics. Gio keeps the semantic ops of a pointer area in a
// tree that a window backend reads only when the OS asks for it (today only
// the Android backend does; see the manual, "Accessibility"). The ops are a
// few bytes each, so a widget declares its role and label in the frame it
// draws, in the same clip as its pointer area.

// sem describes a widget for assistive technology. The zero value adds
// nothing.
type sem struct {
	role     semantic.ClassOp
	label    string
	desc     string
	selected bool
	disabled bool
}

// set reports whether the description says anything.
func (d sem) set() bool { return d.role != semantic.Unknown || d.label != "" || d.desc != "" }

// add writes the ops into the current clip.
func (d sem) add(o *op.Ops) {
	if !d.set() {
		return
	}
	if d.role != semantic.Unknown {
		d.role.Add(o)
	}
	if d.label != "" {
		semantic.LabelOp(d.label).Add(o)
	}
	if d.desc != "" {
		semantic.DescriptionOp(d.desc).Add(o)
	}
	if d.selected {
		semantic.SelectedOp(true).Add(o)
	}
	if d.disabled {
		semantic.EnabledOp(false).Add(o)
	}
}

// Roles used by the shell. Gio knows only a few classes, so a tab is a radio
// button, a menu item or tree row is a button (with selected for the row that
// is current) and a dialog or panel is a labelled group (no class).
const (
	roleButton = semantic.Button
	roleTab    = semantic.RadioButton
	roleCheck  = semantic.CheckBox
	roleEdit   = semantic.Editor
	roleGroup  = semantic.Unknown
)

// itemSem describes a menu row: a button, a ticked check box for a setting
// that is on, with the key (or "submenu") as the description.
func (s *state) itemSem(it menuItem, enabled bool) sem {
	d := sem{role: roleButton, label: s.itemTitle(it), disabled: !enabled}
	if s.itemChecked(it) {
		d.role, d.selected = roleCheck, true
	}
	switch {
	case it.sub != nil:
		d.desc = s.tr.T("a11y_submenu")
	case it.cmd != "":
		d.desc = s.shortcut(it.cmd)
	}
	return d
}

// treeRowSem describes a row of the project tree: a folder says whether it
// is open.
func (s *state) treeRowSem(n *node, selected bool) sem {
	d := sem{role: roleButton, label: n.name, selected: selected}
	if n.dir {
		d.desc = s.tr.T("a11y_collapsed")
		if n.open {
			d.desc = s.tr.T("a11y_expanded")
		}
	}
	return d
}

// btnSem describes a button.
func btnSem(label string) sem { return sem{role: roleButton, label: label} }

// areaS is area with semantics.
func areaS(gtx layout.Context, tag *hit, r image.Rectangle, kinds pointer.Kind, cursor pointer.Cursor, d sem) []pointer.Event {
	evs := areaEvents(gtx, tag, kinds, false)
	areaOpS(gtx, tag, r, cursor, d)
	return evs
}

// rowS is areaS for a clickable row that sits on top of a scrolling list
// whose own area is underneath. Gio stops hit-testing at the first area that
// does not pass events on, so an ordinary row area would swallow the wheel
// and the list would not scroll over its rows. The row passes events on to
// the areas below it, which take what the row does not ask for: pass it
// only kinds the list below does not take (a list area that takes Press
// would get the row's clicks too).
func rowS(gtx layout.Context, tag *hit, r image.Rectangle, kinds pointer.Kind, cursor pointer.Cursor, d sem) []pointer.Event {
	evs := areaEvents(gtx, tag, kinds, false)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	areaOpS(gtx, tag, r, cursor, d)
	pass.Pop()
	return evs
}

// areaXS is areaX with semantics.
func areaXS(gtx layout.Context, tag *hit, r image.Rectangle, kinds pointer.Kind, cursor pointer.Cursor, d sem) []pointer.Event {
	evs := areaEvents(gtx, tag, kinds, true)
	areaOpS(gtx, tag, r, cursor, d)
	return evs
}

// areaOpS is areaOp with semantics.
func areaOpS(gtx layout.Context, tag *hit, r image.Rectangle, cursor pointer.Cursor, d sem) {
	st := op.Offset(r.Min).Push(gtx.Ops)
	cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
	cursor.Add(gtx.Ops)
	d.add(gtx.Ops)
	event.Op(gtx.Ops, tag)
	cl.Pop()
	st.Pop()
}

// semOnly marks r (window coordinates) with semantics and no pointer
// handling: a label for a part that only shows something (the status bar, a
// panel).
func semOnly(gtx layout.Context, r image.Rectangle, d sem) {
	if !d.set() {
		return
	}
	st := op.Offset(r.Min).Push(gtx.Ops)
	cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
	d.add(gtx.Ops)
	cl.Pop()
	st.Pop()
}

// panelSem describes a dock-like panel drawn with one pointer area: the
// parts inside it are hit-tested by hand and have no nodes of their own.
// Gio has no class for a panel or a dialog, so role (the translated word)
// goes in the description.
func panelSem(label, role string) sem { return sem{label: label, desc: role} }

// dlgSem describes a dialog box by its title.
func (s *state) dlgSem(title string) sem { return panelSem(title, s.tr.T("a11y_dialog")) }
