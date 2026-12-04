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

// Clamp keeps the caret and the selection inside the buffer. A view calls it
// before it is laid out when another view may have shortened the text.
func (e *Editor) Clamp() {
	n := e.Buf.Len()
	e.caret = min(e.caret, n)
	e.anchor = min(e.anchor, n)
}
