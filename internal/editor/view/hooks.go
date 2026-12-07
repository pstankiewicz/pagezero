package view

import (
	"gioui.org/io/key"
	"gioui.org/layout"
)

// Hooks for the IDE shell: menus run editor commands, and a buffer shown in
// two views can be edited from the other one.

// Do runs the editor command a key press would run (Ctrl+Z, Ctrl+C,
// Ctrl+A...) as if the key was pressed in this editor. It must be called
// while a frame is laid out, because Cut, Copy and Paste use the clipboard.
func (e *Editor) Do(gtx layout.Context, name key.Name, mods key.Modifiers) {
	e.command(gtx, key.Event{Name: name, Modifiers: mods, State: key.Press})
}

// Consumes reports whether a focused editor takes the key for itself, so a
// window-wide binding of the same key would never be seen while an editor has
// the focus. The IDE tests use it to keep the key maps free of such
// collisions.
func Consumes(name key.Name, mods key.Modifiers) bool {
	var e Editor
	for _, f := range e.filters() {
		kf, ok := f.(key.Filter)
		if !ok || kf.Focus == nil || kf.Name != name {
			continue
		}
		if mods&kf.Required == kf.Required && mods&^(kf.Required|kf.Optional) == 0 {
			return true
		}
	}
	return false
}

// Clamp keeps every caret and selection inside the buffer and drops folds
// that lie beyond its last line. A view calls it before it is laid out as a
// safety net: views of a shared buffer already follow the other views' edits
// through the buffer listener.
func (e *Editor) Clamp() {
	n := e.Buf.Len()
	changed := false
	for i := range e.carets {
		c := &e.carets[i]
		if c.anchor > n || c.head > n {
			c.anchor, c.head = min(c.anchor, n), min(c.head, n)
			c.pref = -1
			changed = true
		}
	}
	if changed {
		e.normalize()
		e.box = nil
	}
	if last := e.Buf.Lines() - 1; len(e.folds.regions) > 0 && e.folds.regions[len(e.folds.regions)-1].Start > last {
		keep := e.folds.regions[:0]
		for _, r := range e.folds.regions {
			if r.Start <= last {
				keep = append(keep, r)
			}
		}
		e.folds.regions = keep
		e.invalidateFolds()
	}
}
