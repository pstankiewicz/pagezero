package view

import (
	"bytes"
	"image"
	"io"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/c64/pettext"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/macro"
)

// maxPaste bounds text taken from the clipboard.
const maxPaste = 16 << 20

// Events the editor reports to its owner.
type (
	// SaveEvent asks the owner to save the buffer (Ctrl+S / Cmd+S).
	SaveEvent struct{}
	// GutterClick reports a click in the breakpoint column of a line (0-based).
	GutterClick struct{ Line int }
	// GutterContext reports a right click in the breakpoint column of a line
	// (0-based); At is the point of the click in the editor's coordinates,
	// where a menu can open.
	GutterContext struct {
		Line int
		At   image.Point
	}
	// BulbClick reports a click on the lightbulb of a line (0-based); At is
	// the bottom left of the bulb in the editor's coordinates, where a menu
	// of the fixes can open.
	BulbClick struct {
		Line int
		At   image.Point
	}
	// BookmarkClick reports a click in the bookmark column of a line
	// (0-based).
	BookmarkClick struct{ Line int }
	// LensClick reports a click on an action chip (see Editor.Lens) of a line
	// (0-based); Index is the position of the label in the list.
	LensClick struct{ Line, Index int }
	// EscapeEvent reports Esc when the editor had nothing to cancel (a single
	// caret), so the owner can close a panel or search with it.
	EscapeEvent struct{}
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
	// Accessibility: a text editor with a name. The text itself is not
	// exposed; Gio has no text interface for assistive technology.
	semantic.Editor.Add(gtx.Ops)
	if e.SemanticLabel != "" {
		semantic.LabelOp(e.SemanticLabel).Add(gtx.Ops)
	}
}

// Key bindings, besides the usual editing keys (all with the platform's
// shortcut modifier, Ctrl or Cmd, unless noted):
//
//	Alt+Click              add a caret (or remove the one that is there)
//	Ctrl+Alt+Up/Down       add a caret above / below (also Cmd+Alt on macOS,
//	                       where the keymap shows Cmd+Alt)
//	Ctrl+D                 add the next occurrence of the selection or word
//	Ctrl+Shift+L           select all occurrences
//	Esc                    back to one caret
//	Alt+Up/Down            move the lines up / down (Ctrl+Shift+Up/Down off a
//	                       Mac); Alt+Shift+Up/Down on a Mac duplicate them
//	Alt+Shift+drag/arrows  column selection (Cmd+Alt+Shift+arrows on macOS,
//	                       where Alt+Shift+arrows select words)
//	Ctrl+Shift+[ / ]       fold / unfold at the caret
//	Ctrl+K Ctrl+0 / Ctrl+J fold all / unfold all
//	Ctrl+K Ctrl+8          fold all comments
func (e *Editor) filters() []event.Filter {
	const nav = key.ModShortcutAlt | key.ModShift | key.ModCtrl
	const multi = key.ModShift | key.ModCtrl | key.ModShortcut
	fs := []event.Filter{
		key.FocusFilter{Target: e},
		transfer.TargetFilter{Target: e, Type: "application/text"},
		pointer.Filter{
			Target:  e,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Scroll | pointer.Move | pointer.Leave | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		},
		key.Filter{Focus: e, Name: key.NameEnter, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NameReturn, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NameTab, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NameEscape},
		key.Filter{Focus: e, Name: key.NameSpace, Required: key.ModCtrl},
		key.Filter{Focus: e, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: e, Name: "Y", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "C", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "V", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "X", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "A", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "S", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "D", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "L", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: "K", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "0", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "8", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "J", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "[", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: "]", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: "{", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: "}", Required: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: key.NameDeleteBackward, Optional: key.ModShortcutAlt | key.ModShift},
		key.Filter{Focus: e, Name: key.NameDeleteForward, Optional: key.ModShortcutAlt | key.ModShift},
		key.Filter{Focus: e, Name: key.NameHome, Optional: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: key.NameEnd, Optional: key.ModShortcut | key.ModShift},
		key.Filter{Focus: e, Name: key.NamePageDown, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NamePageUp, Optional: key.ModShift},
	}
	if e.vim.m != nil {
		// The Vim mode uses Ctrl with any key (Ctrl-R, Ctrl-O, Ctrl-V ...).
		fs = append(fs, key.Filter{Focus: e, Name: "", Required: key.ModCtrl, Optional: key.ModShift | key.ModAlt},
			key.Filter{Focus: e, Name: key.NameTab, Required: key.ModShift})
	}
	if e.PetsciiKeys {
		for c := '0'; c <= '9'; c++ {
			fs = append(fs, key.Filter{Focus: e, Name: key.Name(c), Required: key.ModCtrl})
			fs = append(fs, key.Filter{Focus: e, Name: key.Name(c), Required: key.ModAlt, Optional: key.ModShift})
		}
		for c := 'A'; c <= 'Z'; c++ {
			fs = append(fs, key.Filter{Focus: e, Name: key.Name(c), Required: key.ModAlt, Optional: key.ModShift})
		}
	}
	for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow} {
		fs = append(fs,
			key.Filter{Focus: e, Name: n, Optional: nav},
			// Alt with Ctrl (carets above/below) or Shift (column selection).
			key.Filter{Focus: e, Name: n, Required: key.ModAlt, Optional: multi},
		)
	}
	return fs
}

// Focus asks for keyboard focus.
func (e *Editor) Focus(gtx layout.Context) { gtx.Execute(key.FocusCmd{Tag: e}) }

func (e *Editor) update(gtx layout.Context) {
	e.vimTick(gtx)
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
			e.hoverKey(ev)
			if ev.State == key.Press {
				if e.snipKey(ev) {
					e.macroKey(ev)
					continue
				}
				if e.vim.m != nil && e.vimInserting() && e.petsciiKey(ev) {
					e.dropEdit = true // a PETSCII key typed in insert mode
					continue
				}
				if e.vimTakes(ev) {
					if k, ok := vimKeyOf(ev); ok {
						e.vim.m.Feed(k)
						e.vimAfter(gtx)
					}
					continue
				}
				if e.petsciiKey(ev) {
					e.dropEdit = true
					e.macroSkip("petscii")
					continue
				}
				e.recKey = true
				e.command(gtx, ev)
				e.recKey = false
			}
		case key.EditEvent:
			if e.dropEdit || !e.dropTextAt.IsZero() && e.dropTextAt.Equal(gtx.Now) {
				continue
			}
			if e.vim.m != nil {
				e.vimText(gtx, ev.Text)
				continue
			}
			// IME composition is not supported yet: the text replaces the
			// selections, whatever range the event names.
			e.box = nil
			e.HideHover()
			if macroTextOK(ev.Text) {
				e.macroEmit(macro.Step{Kind: macro.KindText, Text: ev.Text})
			} else if ev.Text != "" {
				e.macroSkip("long")
			}
			kind := buffer.Typing
			if strings.ContainsRune(ev.Text, '\n') {
				kind = buffer.Other
			}
			e.typeText([]byte(ev.Text), kind)
			e.afterTyped(ev.Text)
		case transfer.DataEvent:
			r := ev.Open()
			data, err := io.ReadAll(io.LimitReader(r, maxPaste))
			r.Close()
			if err == nil && !e.vimPaste(gtx, data) {
				if macroTextOK(string(data)) {
					e.macroEmit(macro.Step{Kind: macro.KindPaste, Text: string(data)})
				} else if len(data) > 0 {
					e.macroSkip("long")
				}
				e.pasteText(data)
			}
		case pointer.Event:
			e.pointer(gtx, ev)
		}
	}
	e.dropEdit = false
	e.dropTextAt = time.Time{}
	e.snipCheck()
	if e.drag == dragText || e.drag == dragBox {
		if ox, oy := e.dragOver(); ox != 0 || oy != 0 {
			e.dragStep(gtx)
		}
	}
}

// dragStepEvery is the time between two sideways scroll steps of a drag that
// is past the edge of the text.
const dragStepEvery = 40 * time.Millisecond

// dragOver says how far (in pixels, negative to the left and up) the pointer
// of a drag is past the text area; (0, 0) when it is inside.
func (e *Editor) dragOver() (x, y int) {
	if e.advance <= 0 {
		return 0, 0
	}
	switch px, textW := e.dragPt.X, e.size.X-e.mm.w; {
	case px < e.gutterW:
		x = px - e.gutterW
	case px >= textW:
		x = px - textW + 1
	}
	switch py := e.dragPt.Y; {
	case py < 0:
		y = py
	case py >= e.size.Y:
		y = py - e.size.Y + 1
	}
	return x, y
}

// dragStep follows the pointer of a text or column drag: past the edge of the
// text it scrolls, sideways and up or down, a step per dragStepEvery (faster
// the further the pointer is), and asks for another frame, so a held pointer
// keeps scrolling.
func (e *Editor) dragStep(gtx layout.Context) {
	pt := e.dragPt
	if ox, oy := e.dragOver(); ox != 0 || oy != 0 {
		if e.dragAt.IsZero() || gtx.Now.Sub(e.dragAt) >= dragStepEvery {
			e.dragAt = gtx.Now
			if ox != 0 {
				n := 1 + min(abs(ox)*64/(int(e.advance)*4), 20)
				if ox < 0 {
					n = -n
				}
				e.ScrollCols(n)
			}
			if oy != 0 {
				n := 1 + min(abs(oy)/(e.lineH*2), 10)
				if oy < 0 {
					n = -n
				}
				e.scrollLines(n)
			}
		}
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(dragStepEvery)})
		pt.X = min(max(pt.X, e.gutterW), max(e.size.X-e.mm.w-1, e.gutterW))
		pt.Y = min(max(pt.Y, 0), max(e.size.Y-1, 0))
	}
	switch e.drag {
	case dragText:
		p := e.prim()
		off, end := e.hitAt(pt)
		p.head = e.settleHead(p.head, off)
		p.pref, p.end = -1, end && p.head == off
		e.normalize()
		e.ensureLineVisible()
	case dragBox:
		if e.box != nil {
			line, col := e.boxPoint(pt)
			e.box.hLine = min(line, e.Buf.Lines()-1)
			e.box.hCol = col
			e.applyBox()
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// colAt returns the display column under x, rounded to the nearest column
// edge and not limited to the length of the line.
func (e *Editor) colAt(x int) int {
	return e.left + (max(x-e.gutterW, 0)*64+int(e.advance)/2)/int(e.advance)
}

// boxPoint returns the line and display column of a column selection under
// a point: with wrapping, the column of the line on the row under it.
func (e *Editor) boxPoint(pt image.Point) (line, col int) {
	if !e.wrap.on {
		return e.lineAtRow(max(pt.Y, 0) / e.lineH), e.colAt(pt.X)
	}
	g, ok := e.screenRow(max(pt.Y, 0) / e.lineH)
	if !ok {
		return e.Buf.Lines(), e.colAt(pt.X)
	}
	return g.ln, max(e.colAtRow(g, pt.X), 0)
}

func (e *Editor) pointer(gtx layout.Context, ev pointer.Event) {
	pt := ev.Position.Round()
	switch ev.Kind {
	case pointer.Move:
		if _, ok := e.stickyAt(pt); ok {
			e.HideHover()
			return
		}
		e.hoverMove(pt, gtx.Now)
		if e.hov.armed {
			gtx.Execute(op.InvalidateCmd{At: e.hov.due})
		}
	case pointer.Leave, pointer.Cancel:
		e.HideHover()
	case pointer.Press:
		e.HideHover()
		if e.completionPress(pt, ev) {
			gtx.Execute(key.FocusCmd{Tag: e})
			return
		}
		if line, ok := e.stickyAt(pt); ok {
			// A click on a pinned line goes to its scope.
			if ev.Buttons == pointer.ButtonPrimary {
				gtx.Execute(key.FocusCmd{Tag: e})
				e.cmp = nil
				e.JumpToLine(line)
			}
			return
		}
		if ev.Buttons == pointer.ButtonSecondary && (e.Marks != nil && pt.X < e.markW || e.inBookmarkCol(pt.X)) {
			if line := e.lineAtRow(max(pt.Y, 0) / e.lineH); line < e.Buf.Lines() {
				gtx.Execute(key.FocusCmd{Tag: e})
				e.events = append(e.events, GutterContext{Line: line, At: pt})
			}
			return
		}
		ctrlClick := e.CtrlClickMenu && ev.Buttons == pointer.ButtonPrimary && ev.Modifiers.Contain(key.ModCtrl)
		if (ev.Buttons == pointer.ButtonSecondary || ctrlClick) && pt.X >= e.gutterW && pt.X < e.size.X-e.mm.w {
			gtx.Execute(key.FocusCmd{Tag: e})
			e.cmp = nil
			e.pressContext(pt)
			return
		}
		if ev.Buttons != pointer.ButtonPrimary || ctrlClick {
			return
		}
		gtx.Execute(key.FocusCmd{Tag: e})
		e.cmp = nil
		e.HideHover()
		if e.mm.w > 0 && pt.X >= e.size.X-e.mm.w {
			e.drag = dragMinimap
			e.mmScroll(pt.Y)
			return
		}
		if e.Marks != nil && pt.X < e.markW {
			// A click in the breakpoint column does not move the caret.
			if line := e.lineAtRow(max(pt.Y, 0) / e.lineH); line < e.Buf.Lines() {
				e.events = append(e.events, GutterClick{Line: line})
			}
			return
		}
		if e.Bulb != nil && pt.X >= e.markW && pt.X < e.markW+e.bulbW {
			// A click on a lightbulb does not move the caret either.
			row := max(pt.Y, 0) / e.lineH
			if line := e.lineAtRow(row); line < e.Buf.Lines() && e.Bulb(line) {
				e.events = append(e.events, BulbClick{Line: line, At: image.Pt(e.markW, (row+1)*e.lineH)})
			}
			return
		}
		if e.inBookmarkCol(pt.X) {
			// A click in the bookmark column does not move the caret.
			if line := e.lineAtRow(max(pt.Y, 0) / e.lineH); line < e.Buf.Lines() {
				e.events = append(e.events, BookmarkClick{Line: line})
			}
			return
		}
		if pt.X < e.gutterW {
			if pt.X >= e.gutterW-e.foldColW() { // the fold column
				if line := e.lineAtRow(max(pt.Y, 0) / e.lineH); line < e.Buf.Lines() {
					e.ToggleFold(line)
				}
			}
			return
		}
		if line, idx, ok := e.lensAt(pt); ok {
			e.events = append(e.events, LensClick{Line: line, Index: idx})
			return
		}
		e.pressText(ev.Modifiers, pt)
	case pointer.Drag:
		e.dragPt = pt
		if e.drag == dragMinimap {
			e.mmScroll(pt.Y)
		} else {
			e.dragStep(gtx)
		}
	case pointer.Release:
		if e.drag == dragText {
			e.vimClicked()
		}
		e.drag = dragNone
		e.dragAt = time.Time{}
	case pointer.Scroll:
		if e.completionScroll(pt, ev.Scroll.Y) || e.hoverScroll(pt, ev.Scroll.Y) {
			return
		}
		e.HideHover()
		dx, dy := ev.Scroll.X, ev.Scroll.Y
		if ev.Modifiers.Contain(key.ModShift) && dx == 0 && !e.wrap.on {
			dx, dy = dy, 0 // Shift+wheel scrolls sideways
		}
		e.scrollAcc += int(dy)
		n := e.scrollAcc / e.lineH
		e.scrollAcc -= n * e.lineH
		e.scrollLines(n)
		if adv := int(e.advance) / 64; adv > 0 {
			e.scrollAccX += int(dx)
			n := e.scrollAccX / adv
			e.scrollAccX -= n * adv
			e.ScrollCols(n)
		}
	}
}

// pressText handles a primary-button press in the text area.
func (e *Editor) pressText(mods key.Modifiers, pt image.Point) {
	e.macroSkip("mouse")
	alt, shift := mods.Contain(key.ModAlt), mods.Contain(key.ModShift)
	e.drag = dragText
	e.dragPt, e.dragAt = pt, time.Time{}
	switch {
	case alt && shift: // column selection
		line, col := e.boxPoint(pt)
		line = min(line, e.Buf.Lines()-1)
		e.box = &box{line, col, line, col}
		e.drag = dragBox
		e.applyBox()
	case alt:
		off, end := e.hitAt(pt)
		e.AddCaret(off)
		if p := e.prim(); p.empty() && p.head == off {
			p.end = end
		}
	case shift:
		e.box = nil
		e.CollapseCarets()
		p := e.prim()
		off, end := e.hitAt(pt)
		p.head = e.settleHead(p.head, off)
		p.pref, p.end = -1, end && p.head == off
	default:
		off, end := e.hitAt(pt)
		e.box = nil
		e.carets = append(e.carets[:0], cursor{anchor: off, head: off, pref: -1, prim: true, end: end})
		e.primary = 0
		if mods.Contain(key.ModShortcut) {
			e.events = append(e.events, DefinitionEvent{Offset: off})
		}
	}
}

// offsetAt returns the text offset under a point of the widget.
func (e *Editor) offsetAt(p image.Point) int {
	off, _ := e.hitAt(p)
	return off
}

func (e *Editor) command(gtx layout.Context, ev key.Event) {
	shift := ev.Modifiers.Contain(key.ModShift)
	word := ev.Modifiers.Contain(key.ModShortcutAlt)
	short := ev.Modifiers.Contain(key.ModShortcut)
	alt := ev.Modifiers.Contain(key.ModAlt)
	arrow := ev.Name == key.NameLeftArrow || ev.Name == key.NameRightArrow || ev.Name == key.NameUpArrow || ev.Name == key.NameDownArrow

	if ev.Name == key.NameSpace && ev.Modifiers == key.ModCtrl {
		if e.recKey {
			e.macroSkip("completion")
		}
		e.events = append(e.events, CompleteEvent{})
		return
	}
	if e.cmp != nil && e.completionKey(ev) {
		return
	}
	if e.recKey {
		e.macroKey(ev)
	}
	if e.chord {
		e.chord = false
		if short {
			switch ev.Name {
			case "0":
				e.FoldAll()
				return
			case "J":
				e.UnfoldAll()
				return
			case "8":
				e.FoldComments()
				return
			}
		}
	}
	// Move and duplicate lines: Option+Up/Down and Option+Shift+Up/Down on a
	// Mac, Ctrl+Shift+Up/Down (move) elsewhere.
	if move, dup, ok := lineChord(ev); ok {
		e.box = nil
		down := ev.Name == key.NameDownArrow
		switch {
		case move && down:
			e.MoveSelectedLines(1)
		case move:
			e.MoveSelectedLines(-1)
		case dup:
			e.DuplicateLines(down)
		}
		return
	}
	// Carets above and below, column selection by keyboard.
	if arrow && alt {
		caretKey := ev.Modifiers.Contain(key.ModCtrl) || runtime.GOOS == "darwin" && short ||
			runtime.GOOS != "darwin" && ev.Modifiers == key.ModAlt
		if caretKey && !shift && (ev.Name == key.NameUpArrow || ev.Name == key.NameDownArrow) {
			e.box = nil
			if ev.Name == key.NameUpArrow {
				e.AddCaretAbove()
			} else {
				e.AddCaretBelow()
			}
			return
		}
		if shift && (runtime.GOOS != "darwin" || short) {
			switch ev.Name {
			case key.NameLeftArrow:
				e.boxMove(0, -1)
			case key.NameRightArrow:
				e.boxMove(0, 1)
			case key.NameUpArrow:
				e.boxMove(-1, 0)
			case key.NameDownArrow:
				e.boxMove(1, 0)
			}
			return
		}
	}
	e.box = nil

	switch ev.Name {
	case key.NameLeftArrow:
		e.eachCursor(func(c *cursor) {
			if !shift && !c.empty() {
				e.moveCursor(c, c.lo(), false)
			} else if word {
				e.moveCursor(c, e.wordLeft(c.head), shift)
			} else {
				e.moveCursor(c, e.runeLeft(c.head), shift)
			}
		})
	case key.NameRightArrow:
		e.eachCursor(func(c *cursor) {
			if !shift && !c.empty() {
				e.moveCursor(c, c.hi(), false)
			} else if word {
				e.moveCursor(c, e.wordRight(c.head), shift)
			} else {
				e.moveCursor(c, e.runeRight(c.head), shift)
			}
		})
	case key.NameUpArrow:
		e.moveLines(-1, shift)
	case key.NameDownArrow:
		e.moveLines(1, shift)
	case key.NamePageUp:
		e.scrollLines(-(e.visLines - 1))
		e.moveLines(-(e.visLines - 1), shift)
	case key.NamePageDown:
		e.scrollLines(e.visLines - 1)
		e.moveLines(e.visLines-1, shift)
	case key.NameHome:
		e.eachCursor(func(c *cursor) {
			if short {
				e.moveCursor(c, 0, shift)
				return
			}
			if off, ok := e.wrapHome(*c); ok {
				e.moveCursor(c, off, shift)
				return
			}
			line, _ := e.Buf.LineOf(c.head)
			start := e.Buf.LineStart(line)
			indent := start
			for indent < e.Buf.LineEnd(line) && isBlank(e.Buf.ByteAt(indent)) {
				indent++
			}
			if c.head == indent {
				e.moveCursor(c, start, shift)
			} else {
				e.moveCursor(c, indent, shift)
			}
		})
	case key.NameEnd:
		e.eachCursor(func(c *cursor) {
			if short {
				e.moveCursor(c, e.Buf.Len(), shift)
				return
			}
			if off, ok := e.wrapEnd(*c); ok {
				e.moveCursor(c, off, shift)
				c.end = c.head == off
				return
			}
			line, _ := e.Buf.LineOf(c.head)
			e.moveCursor(c, e.Buf.LineEnd(line), shift)
		})
	case key.NameDeleteBackward:
		e.deleteRanges(func(c cursor) (int, int) {
			if word {
				return e.wordLeft(c.head), c.head
			}
			return e.runeLeft(c.head), c.head
		})
	case key.NameDeleteForward:
		e.deleteRanges(func(c cursor) (int, int) {
			if word {
				return c.head, e.wordRight(c.head)
			}
			return c.head, e.runeRight(c.head)
		})
	case key.NameReturn, key.NameEnter:
		e.newline()
	case key.NameTab:
		if shift {
			return // outdent arrives with block editing
		}
		e.typeText([]byte{'\t'}, buffer.Typing)
	case key.NameEscape:
		if len(e.carets) > 1 {
			e.CollapseCarets()
		} else {
			e.events = append(e.events, EscapeEvent{})
		}
	case "Z":
		if shift {
			e.redo()
		} else {
			e.undo()
		}
	case "Y":
		e.redo()
	case "A":
		e.carets = append(e.carets[:0], cursor{anchor: 0, head: e.Buf.Len(), pref: -1, prim: true})
		e.primary = 0
	case "C", "X":
		data := e.selectedText()
		if len(data) == 0 {
			return
		}
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(bytes.NewReader(data))})
		if ev.Name == "X" {
			e.cutSelections()
		}
	case "V":
		gtx.Execute(clipboard.ReadCmd{Tag: e})
	case "S":
		e.events = append(e.events, SaveEvent{})
	case "D":
		e.AddNextOccurrence()
	case "L":
		if shift {
			e.SelectAllOccurrences()
		}
	case "K":
		e.chord = true
	case "[", "{":
		e.FoldCaret()
	case "]", "}":
		e.UnfoldCaret()
	}
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// moveLines moves every caret n visible lines, keeping its display column.
func (e *Editor) moveLines(n int, extend bool) {
	if e.wrap.on {
		e.eachCursor(func(c *cursor) {
			off, end, pref, _ := e.vertTarget(*c, n)
			c.head, c.end, c.pref = off, end, pref
			if !extend {
				c.anchor = c.head
			}
		})
		return
	}
	e.eachCursor(func(c *cursor) {
		if c.pref < 0 {
			c.pref = e.displayCol(c.head)
		}
		line, _ := e.Buf.LineOf(c.head)
		v := e.visIndex(line) + n
		switch {
		case v < 0:
			c.head = 0
		case v >= e.visTotal():
			c.head = e.Buf.Len()
		default:
			target := e.lineOfVis(v)
			e.line = e.Buf.Line(target, e.line[:0])
			e.layoutLine(e.line)
			c.head = e.Buf.LineStart(target) + e.offsetAtCol(c.pref)
		}
		if !extend {
			c.anchor = c.head
		}
	})
}

// cellAt returns the PETSCII cell that off lies in or at the edge of: its
// span in buffer offsets. It reports false when PETSCII cells are off or off
// is not at or in a cell.
func (e *Editor) cellAt(off int) (lo, hi int, ok bool) {
	if e.Petscii.Mode == pettext.None || off < 0 || off > e.Buf.Len() {
		return 0, 0, false
	}
	line, _ := e.Buf.LineOf(off)
	start := e.Buf.LineStart(line)
	text := e.Buf.Line(line, nil)
	if len(text) > 4000 {
		return 0, 0, false
	}
	for _, sp := range pettext.Scan(text, e.Petscii, nil) {
		if sp.End-sp.Start > 1 && off >= start+sp.Start && off <= start+sp.End {
			return start + sp.Start, start + sp.End, true
		}
	}
	return 0, 0, false
}

func (e *Editor) runeLeft(off int) int {
	if off <= 0 {
		return 0
	}
	if lo, hi, ok := e.cellAt(off); ok && off > lo && off <= hi {
		return lo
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
	if lo, hi, ok := e.cellAt(off); ok && off >= lo && off < hi {
		return hi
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

// InsertText replaces the selections with typed text, exactly as typing
// does. It exists for the budget measurements and tests.
func (e *Editor) InsertText(s string) { e.typeText([]byte(s), buffer.Typing) }

// edit changes the buffer for a single caret, keeps the highlighter in step
// and moves the caret after the new text.
func (e *Editor) edit(start, end int, text []byte, kind buffer.Kind) {
	line, _ := e.Buf.LineOf(start)
	endLine, _ := e.Buf.LineOf(end)
	e.own++
	at, err := e.Buf.Edit(start, end, text, kind)
	e.own--
	if err != nil {
		return
	}
	if e.HL != nil {
		e.HL.Edited(line, endLine-line, bytes.Count(text, []byte{'\n'}))
	}
	e.carets = append(e.carets[:0], cursor{anchor: at, head: at, pref: -1, prim: true})
	e.primary = 0
	e.ensureVisible()
}

// UndoStep reverts the last undo step, as the Undo command does.
func (e *Editor) UndoStep() { e.undo() }

func (e *Editor) undo() {
	e.own++
	at, ok := e.Buf.Undo()
	e.own--
	if ok {
		e.afterHistory(at)
	}
}

func (e *Editor) redo() {
	e.own++
	at, ok := e.Buf.Redo()
	e.own--
	if ok {
		e.afterHistory(at)
	}
}

// afterHistory puts the carets where the undone or redone step had them.
func (e *Editor) afterHistory(at int) {
	e.snip = nil
	if e.HL != nil {
		e.HL.Reset()
	}
	e.box = nil
	if sels := e.Buf.Restored(); len(sels) > 0 {
		e.setSels(sels)
	} else {
		at = min(at, e.Buf.Len())
		e.carets = append(e.carets[:0], cursor{anchor: at, head: at, pref: -1, prim: true})
		e.primary = 0
	}
	e.revealCarets()
}

// DropText drops the text that arrives in this frame: the window ran a
// command for the key that typed it. On a Mac, Option with a letter types a
// character (Option+Shift+F is "Ï") as well as being a shortcut; the text
// comes before the key, so the editor is told before it reads its events.
func (e *Editor) DropText(gtx layout.Context) { e.dropTextAt = gtx.Now }

// lineChord says whether ev is a key of Move Line Up/Down (move) or, on a
// Mac, of Duplicate Line Up/Down (dup).
func lineChord(ev key.Event) (move, dup, ok bool) {
	if ev.Name != key.NameUpArrow && ev.Name != key.NameDownArrow {
		return false, false, false
	}
	if runtime.GOOS == "darwin" {
		switch ev.Modifiers {
		case key.ModAlt:
			return true, false, true
		case key.ModAlt | key.ModShift:
			return false, true, true
		}
		return false, false, false
	}
	if ev.Modifiers == key.ModCtrl|key.ModShift {
		return true, false, true
	}
	return false, false, false
}
