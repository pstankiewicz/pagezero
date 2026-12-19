package view

import (
	"runtime"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/macro"
	"pagezero/internal/snippet"
)

// Keyboard macros. The editor tells its owner (MacroRec) every key, text,
// paste, completion and snippet it handles in the normal (not Vim) mode, as
// macro steps, and plays steps back with MacroStep. What the owner runs
// itself (the editor commands of the menus, the find text) it records on its
// own. Nothing is recorded or played in the Vim mode, which has its own
// registers.

// macroOn says whether an input is to be recorded now.
func (e *Editor) macroOn() bool {
	return e.MacroRec != nil && e.vim.m == nil && !e.replaying
}

// macroEmit hands a step to the recorder.
func (e *Editor) macroEmit(st macro.Step) {
	if !e.macroOn() {
		return
	}
	if err := st.Check(); err != nil && st.Kind != macro.KindSkip {
		e.MacroRec(macro.Step{Kind: macro.KindSkip, Text: "long"})
		return
	}
	e.MacroRec(st)
}

// macroSkip tells the recorder that an input is not recorded; what names it
// ("mouse", "undo", "save", "completion", "petscii", "long").
func (e *Editor) macroSkip(what string) {
	e.macroEmit(macro.Step{Kind: macro.KindSkip, Text: what})
}

// macroKey records a key press that command is about to handle.
func (e *Editor) macroKey(ev key.Event) {
	if !e.macroOn() {
		return
	}
	short := ev.Modifiers.Contain(key.ModShortcut)
	switch {
	case short && ev.Name == "S":
		e.macroSkip("save")
		return
	case short && (ev.Name == "Z" || ev.Name == "Y"):
		e.macroSkip("undo")
		return
	case short && ev.Name == "V":
		return // the pasted text is recorded when it arrives
	}
	e.macroEmit(macro.Step{Kind: macro.KindKey, Key: macro.FormatKey(ev.Name, ev.Modifiers, runtime.GOOS == "darwin")})
}

// macroCompletion records an accepted completion or snippet: text replaces
// the back bytes before the cursor.
func (e *Editor) macroCompletion(kind, text string, back int) {
	if !e.macroOn() {
		return
	}
	if back < 0 || back > macro.MaxBack || text == "" {
		e.macroSkip("completion")
		return
	}
	e.macroEmit(macro.Step{Kind: kind, Text: text, Back: back})
}

// MacroBegin starts the playback of one run of a macro: edits made until
// MacroEnd never merge with earlier ones. It returns what MacroEnd needs.
func (e *Editor) MacroBegin() int {
	e.replaying = true
	e.cmp, e.box = nil, nil
	e.Buf.Seal()
	return e.Buf.UndoLen()
}

// MacroEnd ends a run: everything it edited is one undo step.
func (e *Editor) MacroEnd(mark int) {
	e.Buf.JoinSince(mark)
	e.replaying = false
}

// Replaying reports whether a run is under way (between MacroBegin and
// MacroEnd).
func (e *Editor) Replaying() bool { return e.replaying }

// MacroStep plays one recorded step as the editor itself would have handled
// it. gtx is needed by Cut and Copy, which use the clipboard.
func (e *Editor) MacroStep(gtx layout.Context, st macro.Step) {
	was := e.replaying
	e.replaying = true
	defer func() { e.replaying = was }()
	e.cmp = nil
	nev := len(e.events)
	switch st.Kind {
	case macro.KindKey:
		name, mods, err := macro.ParseKey(st.Key)
		if err != nil {
			return
		}
		ev := key.Event{Name: name, Modifiers: mods, State: key.Press}
		if !e.snipKey(ev) {
			e.command(gtx, ev)
		}
	case macro.KindText:
		e.box = nil
		e.typeText([]byte(st.Text), buffer.Typing)
	case macro.KindPaste:
		e.box = nil
		e.pasteText([]byte(st.Text))
	case macro.KindInsert:
		at := e.CaretOffset()
		e.edit(max(at-st.Back, 0), at, eolText([]byte(st.Text)), buffer.Other)
	case macro.KindSnippet:
		t, err := snippet.ParseBody(st.Text)
		if err != nil {
			return
		}
		if st.Back > 0 {
			at := e.CaretOffset()
			e.insertSnippetAt(t, max(at-st.Back, 0), at)
		} else {
			e.InsertSnippet(t)
		}
	}
	e.events = e.events[:min(nev, len(e.events))] // a key must not close panels or save
	e.snipCheck()
}

// macroTextOK reports whether text can be a step; used by the recorders.
func macroTextOK(s string) bool { return s != "" && len(s) <= macro.MaxText && utf8.ValidString(s) }
