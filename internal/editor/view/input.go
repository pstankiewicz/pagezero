package view

import (
	"bytes"
	"image"
	"io"
	"strings"
	"unicode/utf8"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"pagezero/internal/editor/buffer"
)

// maxPaste bounds text taken from the clipboard.
const maxPaste = 16 << 20

// Events the editor reports to its owner.
type (
	// SaveEvent asks the owner to save the buffer (Ctrl+S / Cmd+S).
	SaveEvent struct{}
	// GutterClick reports a click in the breakpoint column of a line (0-based).
	GutterClick struct{ Line int }
)

// Events returns and clears the events since the last call.
func (e *Editor) Events() []any {
	ev := e.events
	e.events = nil
	return ev
}

func (e *Editor) registerInput(gtx layout.Context) {
	defer clip.Rect{Max: e.size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, e)
	pointer.CursorText.Add(gtx.Ops)
	key.InputHintOp{Tag: e, Hint: key.HintText}.Add(gtx.Ops)
}

func (e *Editor) filters() []event.Filter {
	const nav = key.ModShortcutAlt | key.ModShift | key.ModCtrl
	return []event.Filter{
		key.FocusFilter{Target: e},
		transfer.TargetFilter{Target: e, Type: "application/text"},
		pointer.Filter{
			Target:  e,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		},
		key.Filter{Focus: e, Name: key.NameEnter, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NameReturn, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NameTab, Optional: key.ModShift},
		key.Filter{Focus: e, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: e, Name: "Y", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "C", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "V", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "X", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "A", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "S", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: key.NameDeleteBackward, Optional: key.ModShortcutAlt | key.ModShift},
		key.Filter{Focus: e, Name: key.NameDeleteForward, Optional: key.ModShortcutAlt | key.ModShift},
		key.Filter{Focus: e, Name: key.NameHome, Optional: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: key.NameEnd, Optional: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: key.NamePageDown, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NamePageUp, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NameLeftArrow, Optional: nav},
		key.Filter{Focus: e, Name: key.NameRightArrow, Optional: nav},
		key.Filter{Focus: e, Name: key.NameUpArrow, Optional: nav},
		key.Filter{Focus: e, Name: key.NameDownArrow, Optional: nav},
	}
}

// Focus asks for keyboard focus.
func (e *Editor) Focus(gtx layout.Context) { gtx.Execute(key.FocusCmd{Tag: e}) }

func (e *Editor) update(gtx layout.Context) {
	filters := e.filters()
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case key.FocusEvent:
			e.focused = ev.Focus
		case key.Event:
			if ev.State == key.Press {
				e.command(gtx, ev)
			}
		case key.EditEvent:
			// IME composition is not supported yet: the text replaces the
			// selection, whatever range the event names.
			kind := buffer.Typing
			if strings.ContainsRune(ev.Text, '\n') {
				kind = buffer.Other
			}
			e.replaceSelection([]byte(ev.Text), kind)
		case transfer.DataEvent:
			r := ev.Open()
			data, err := io.ReadAll(io.LimitReader(r, maxPaste))
			r.Close()
			if err == nil {
				e.replaceSelection(data, buffer.Other)
			}
		case pointer.Event:
			e.pointer(gtx, ev)
		}
	}
}

func (e *Editor) pointer(gtx layout.Context, ev pointer.Event) {
	switch ev.Kind {
	case pointer.Press:
		if ev.Buttons != pointer.ButtonPrimary {
			return
		}
		gtx.Execute(key.FocusCmd{Tag: e})
		if pt := ev.Position.Round(); e.Marks != nil && pt.X < e.markW {
			// A click in the breakpoint column does not move the caret.
			if line := e.top + max(pt.Y, 0)/e.lineH; line < e.Buf.Lines() {
				e.events = append(e.events, GutterClick{Line: line})
			}
			return
		}
		off := e.offsetAt(ev.Position.Round())
		e.caret = off
		if !ev.Modifiers.Contain(key.ModShift) {
			e.anchor = off
		}
		e.prefCol = -1
		e.dragging = true
	case pointer.Drag:
		if e.dragging {
			e.caret = e.offsetAt(ev.Position.Round())
			e.prefCol = -1
			e.ensureVisible()
		}
	case pointer.Release:
		e.dragging = false
	case pointer.Scroll:
		e.scrollAcc += int(ev.Scroll.Y)
		n := e.scrollAcc / e.lineH
		e.scrollAcc -= n * e.lineH
		e.top += n
		e.clampTop()
	}
}

// offsetAt returns the text offset under a point of the widget.
func (e *Editor) offsetAt(p image.Point) int {
	line := e.top + max(p.Y, 0)/e.lineH
	if line >= e.Buf.Lines() {
		return e.Buf.Len()
	}
	col := e.left + (max(p.X-e.gutterW, 0)*64+int(e.advance)/2)/int(e.advance)
	e.line = e.Buf.Line(line, e.line[:0])
	e.layoutLine(e.line)
	return e.Buf.LineStart(line) + e.offsetAtCol(col)
}

func (e *Editor) command(gtx layout.Context, ev key.Event) {
	shift := ev.Modifiers.Contain(key.ModShift)
	word := ev.Modifiers.Contain(key.ModShortcutAlt)
	short := ev.Modifiers.Contain(key.ModShortcut)
	switch ev.Name {
	case key.NameLeftArrow:
		if !shift && e.caret != e.anchor {
			s, _ := e.Selection()
			e.moveTo(s, false)
			return
		}
		if word {
			e.moveTo(e.wordLeft(e.caret), shift)
		} else {
			e.moveTo(e.runeLeft(e.caret), shift)
		}
	case key.NameRightArrow:
		if !shift && e.caret != e.anchor {
			_, t := e.Selection()
			e.moveTo(t, false)
			return
		}
		if word {
			e.moveTo(e.wordRight(e.caret), shift)
		} else {
			e.moveTo(e.runeRight(e.caret), shift)
		}
	case key.NameUpArrow:
		e.moveLines(-1, shift)
	case key.NameDownArrow:
		e.moveLines(1, shift)
	case key.NamePageUp:
		e.top -= e.visLines - 1
		e.moveLines(-(e.visLines - 1), shift)
	case key.NamePageDown:
		e.top += e.visLines - 1
		e.moveLines(e.visLines-1, shift)
	case key.NameHome:
		if short {
			e.moveTo(0, shift)
			return
		}
		line, _ := e.Buf.LineOf(e.caret)
		start := e.Buf.LineStart(line)
		indent := start
		for indent < e.Buf.LineEnd(line) && isBlank(e.Buf.ByteAt(indent)) {
			indent++
		}
		if e.caret == indent {
			e.moveTo(start, shift)
		} else {
			e.moveTo(indent, shift)
		}
	case key.NameEnd:
		if short {
			e.moveTo(e.Buf.Len(), shift)
			return
		}
		line, _ := e.Buf.LineOf(e.caret)
		e.moveTo(e.Buf.LineEnd(line), shift)
	case key.NameDeleteBackward:
		if e.caret != e.anchor {
			e.replaceSelection(nil, buffer.Deleting)
			return
		}
		from := e.runeLeft(e.caret)
		if word {
			from = e.wordLeft(e.caret)
		}
		e.edit(from, e.caret, nil, buffer.Deleting)
	case key.NameDeleteForward:
		if e.caret != e.anchor {
			e.replaceSelection(nil, buffer.Deleting)
			return
		}
		to := e.runeRight(e.caret)
		if word {
			to = e.wordRight(e.caret)
		}
		e.edit(e.caret, to, nil, buffer.Deleting)
	case key.NameReturn, key.NameEnter:
		line, _ := e.Buf.LineOf(e.caret)
		start := e.Buf.LineStart(line)
		indent := start
		for indent < e.caret && isBlank(e.Buf.ByteAt(indent)) {
			indent++
		}
		text := append([]byte{'\n'}, e.Buf.Slice(start, indent, nil)...)
		e.replaceSelection(text, buffer.Other)
	case key.NameTab:
		if shift {
			return // outdent arrives with block editing
		}
		e.replaceSelection([]byte{'\t'}, buffer.Typing)
	case "Z":
		if shift {
			e.redo()
		} else {
			e.undo()
		}
	case "Y":
		e.redo()
	case "A":
		e.anchor, e.caret = 0, e.Buf.Len()
	case "C", "X":
		s, t := e.Selection()
		if s == t {
			return
		}
		data := e.Buf.Slice(s, t, nil)
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(bytes.NewReader(data))})
		if ev.Name == "X" {
			e.replaceSelection(nil, buffer.Other)
		}
	case "V":
		gtx.Execute(clipboard.ReadCmd{Tag: e})
	case "S":
		e.events = append(e.events, SaveEvent{})
	}
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// moveTo moves the caret; with extend the selection anchor stays.
func (e *Editor) moveTo(off int, extend bool) {
	e.caret = min(max(off, 0), e.Buf.Len())
	if !extend {
		e.anchor = e.caret
	}
	e.prefCol = -1
	e.ensureVisible()
}

// moveLines moves the caret n lines, keeping the display column.
func (e *Editor) moveLines(n int, extend bool) {
	if e.prefCol < 0 {
		e.prefCol = e.displayCol(e.caret)
	}
	line, _ := e.Buf.LineOf(e.caret)
	target := line + n
	switch {
	case target < 0:
		e.caret = 0
	case target >= e.Buf.Lines():
		e.caret = e.Buf.Len()
	default:
		e.line = e.Buf.Line(target, e.line[:0])
		e.layoutLine(e.line)
		e.caret = e.Buf.LineStart(target) + e.offsetAtCol(e.prefCol)
	}
	if !extend {
		e.anchor = e.caret
	}
	keep := e.prefCol
	e.ensureVisible()
	e.prefCol = keep
}

func (e *Editor) runeLeft(off int) int {
	if off <= 0 {
		return 0
	}
	var buf [utf8.UTFMax]byte
	from := max(off-utf8.UTFMax, 0)
	s := e.Buf.Slice(from, off, buf[:0])
	_, n := utf8.DecodeLastRune(s)
	return off - max(n, 1)
}

func (e *Editor) runeRight(off int) int {
	if off >= e.Buf.Len() {
		return e.Buf.Len()
	}
	var buf [utf8.UTFMax]byte
	s := e.Buf.Slice(off, off+utf8.UTFMax, buf[:0])
	_, n := utf8.DecodeRune(s)
	return off + max(n, 1)
}

// wordClass groups bytes for word moves: identifier characters, blanks,
// newlines and everything else.
func wordClass(c byte) int {
	switch {
	case c == '\n':
		return 0
	case isBlank(c):
		return 1
	case c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80:
		return 2
	}
	return 3
}

func (e *Editor) wordLeft(off int) int {
	for off > 0 && isBlank(e.Buf.ByteAt(off-1)) {
		off--
	}
	if off == 0 {
		return 0
	}
	cls := wordClass(e.Buf.ByteAt(off - 1))
	if cls == 0 {
		return off - 1
	}
	for off > 0 && wordClass(e.Buf.ByteAt(off-1)) == cls {
		off--
	}
	return off
}

func (e *Editor) wordRight(off int) int {
	n := e.Buf.Len()
	if off >= n {
		return n
	}
	cls := wordClass(e.Buf.ByteAt(off))
	if cls == 0 {
		return off + 1
	}
	for off < n && wordClass(e.Buf.ByteAt(off)) == cls {
		off++
	}
	for off < n && isBlank(e.Buf.ByteAt(off)) {
		off++
	}
	return off
}

// InsertText replaces the selection with typed text, exactly as typing
// does. It exists for the budget measurements and tests.
func (e *Editor) InsertText(s string) { e.replaceSelection([]byte(s), buffer.Typing) }

func (e *Editor) replaceSelection(text []byte, kind buffer.Kind) {
	s, t := e.Selection()
	if s != t && kind == buffer.Typing {
		kind = buffer.Other // replacing a selection is its own undo step
	}
	e.edit(s, t, text, kind)
}

// edit changes the buffer, keeps the highlighter in step and moves the
// caret after the new text.
func (e *Editor) edit(start, end int, text []byte, kind buffer.Kind) {
	line, _ := e.Buf.LineOf(start)
	endLine, _ := e.Buf.LineOf(end)
	at, err := e.Buf.Edit(start, end, text, kind)
	if err != nil {
		return
	}
	if e.HL != nil {
		e.HL.Edited(line, endLine-line, bytes.Count(text, []byte{'\n'}))
	}
	e.moveTo(at, false)
}

func (e *Editor) undo() {
	if at, ok := e.Buf.Undo(); ok {
		e.afterHistory(at)
	}
}

func (e *Editor) redo() {
	if at, ok := e.Buf.Redo(); ok {
		e.afterHistory(at)
	}
}

func (e *Editor) afterHistory(at int) {
	if e.HL != nil {
		e.HL.Reset()
	}
	e.moveTo(at, false)
}
