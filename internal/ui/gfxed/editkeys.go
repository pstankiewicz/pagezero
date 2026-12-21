package gfxed

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
)

// Chord is a key with its modifiers.
type Chord struct {
	Name key.Name
	Mods key.Modifiers
}

// The commands of the keys the editor takes itself (the names the window's
// keymap uses).
const (
	cmdUndo  = "edit.undo"
	cmdRedo  = "edit.redo"
	cmdSave  = "file.save"
	cmdCopy  = "edit.copy"
	cmdPaste = "edit.paste"
)

var editCmds = []string{cmdUndo, cmdRedo, cmdSave, cmdCopy, cmdPaste}

// defaultChords are the keys of the editing commands without a keymap.
var defaultChords = map[string][]Chord{
	cmdUndo:  {{"Z", key.ModShortcut}},
	cmdRedo:  {{"Z", key.ModShortcut | key.ModShift}, {"Y", key.ModShortcut}},
	cmdSave:  {{"S", key.ModShortcut}},
	cmdCopy:  {{"C", key.ModShortcut}},
	cmdPaste: {{"V", key.ModShortcut}},
}

// chords are the keys of an editing command: the window's keymap when it
// gave one (Keys), else the defaults.
func (e *Editor) chords(cmd string) []Chord {
	if e.Keys != nil {
		return e.Keys(cmd)
	}
	return defaultChords[cmd]
}

// editKeyFilters are the filters of the editing commands.
func (e *Editor) editKeyFilters() []event.Filter {
	var fs []event.Filter
	for _, cmd := range editCmds {
		for _, c := range e.chords(cmd) {
			fs = append(fs, key.Filter{Focus: e, Name: c.Name, Required: c.Mods})
		}
	}
	return fs
}

// editKey runs the editing command bound to a key press, if there is one.
func (e *Editor) editKey(ke key.Event) bool {
	for _, cmd := range editCmds {
		for _, c := range e.chords(cmd) {
			if c.Name != ke.Name || c.Mods != ke.Modifiers {
				continue
			}
			switch cmd {
			case cmdUndo:
				e.Undo()
			case cmdRedo:
				e.Redo()
			case cmdSave:
				e.saveReq = true
			case cmdCopy:
				e.Copy()
			case cmdPaste:
				e.Paste()
			}
			return true
		}
	}
	return false
}

// tipKey is the key a tooltip shows for an editing command: the first one it
// has, none when the keymap leaves it unbound.
func (e *Editor) tipKey(cmd string) (key.Name, key.Modifiers) {
	if cs := e.chords(cmd); len(cs) > 0 {
		return cs[0].Name, cs[0].Mods
	}
	return "", 0
}

// tipCmd is tip with the key of an editing command.
func (e *Editor) tipCmd(c ctl, name, cmd string) ctl {
	n, m := e.tipKey(cmd)
	return tip(c, name, n, m)
}
