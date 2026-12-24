package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/ide"
	"pagezero/internal/search"
)

const markUndoSrc = "\t* = $0801\nstart\tlda #1\n\tsta $d020\n\tinx\n\tiny\n\trts\n"

// markUndoRig opens main.asm with a named bookmark on line 3 and a breakpoint
// with everything set on line 4.
func markUndoRig(t *testing.T) (*harness, ide.Breakpoint) {
	t.Helper()
	h := memProject(t, "en", map[string]string{"main.asm": markUndoSrc}, "main.asm")
	h.bm().Set("main.asm", 3, "border")
	h.s.ctl.Breakpoints.Toggle("main.asm", 4)
	h.s.ctl.Breakpoints.Update("main.asm", 4, func(b *ide.Breakpoint) {
		b.Condition, b.Ignore, b.Log, b.Disabled = "x == 3", 2, "x={x}", true
	})
	bp, _ := h.s.ctl.Breakpoints.Get("main.asm", 4)
	return h, bp
}

// checkMarks says the bookmark is on line bmLine with its name and the
// breakpoint on bpLine with everything it had (0: gone).
func checkMarks(t *testing.T, h *harness, want ide.Breakpoint, bmLine, bpLine int) {
	t.Helper()
	if bmLine == 0 {
		if h.bm().Len() != 0 {
			t.Fatalf("bookmarks %+v, want none", h.bm().List())
		}
	} else if g, ok := h.bm().Get("main.asm", bmLine); !ok || g.Name != "border" || h.bm().Len() != 1 {
		t.Fatalf("bookmarks %+v, want border on line %d", h.bm().List(), bmLine)
	}
	if bpLine == 0 {
		if h.s.ctl.Breakpoints.Len() != 0 {
			t.Fatalf("breakpoints %+v, want none", h.s.ctl.Breakpoints.List())
		}
		return
	}
	want.Line = bpLine
	if g, ok := h.s.ctl.Breakpoints.Get("main.asm", bpLine); !ok || g != want || h.s.ctl.Breakpoints.Len() != 1 {
		t.Fatalf("breakpoints %+v, want %+v", h.s.ctl.Breakpoints.List(), want)
	}
}

func (h *harness) undo() { h.s.runCommand(ide.CmdEditUndo); h.frame() }
func (h *harness) redo() { h.s.runCommand(ide.CmdEditRedo); h.frame() }

// Deleting lines 3 and 4 as a whole takes both marks; Undo brings them back
// exactly, Redo takes them again.
func TestUndoOfAMultiLineDeleteRestoresTheMarks(t *testing.T) {
	h, bp := markUndoRig(t)
	b := h.s.doc.Buf
	b.Edit(b.LineStart(2), b.LineStart(4), nil, buffer.Other)
	checkMarks(t, h, bp, 0, 0)
	h.undo()
	if string(b.Bytes()) != markUndoSrc {
		t.Fatalf("text %q", b.Bytes())
	}
	checkMarks(t, h, bp, 3, 4)
	h.redo()
	checkMarks(t, h, bp, 0, 0)
	h.undo()
	checkMarks(t, h, bp, 3, 4)
}

// Vim dd of the breakpoint's line, u brings it back, Ctrl-R removes it again.
func TestUndoOfVimDDRestoresTheBreakpoint(t *testing.T) {
	h, bp := markUndoRig(t)
	h.s.setVim(true, false)
	defer h.s.setVim(false, false)
	h.frame()
	gotoPos(h.s.ed, 3, 0)
	h.typeText("dd")
	h.frame()
	checkMarks(t, h, bp, 3, 0)
	h.typeText("u")
	h.frame()
	checkMarks(t, h, bp, 3, 4)
	h.press("R", key.ModCtrl)
	h.frame()
	checkMarks(t, h, bp, 3, 0)
}

// Vim :m moves the marks with the lines; u moves them back. The session
// state that is saved follows.
func TestVimMoveCarriesTheMarks(t *testing.T) {
	h, bp := markUndoRig(t)
	h.s.setVim(true, false)
	defer h.s.setVim(false, false)
	h.frame()
	h.typeText(":3,4m1")
	h.press(key.NameReturn, 0)
	h.frame()
	if got := string(h.s.doc.Buf.Bytes()); got != "\t* = $0801\n\tsta $d020\n\tinx\nstart\tlda #1\n\tiny\n\trts\n" {
		t.Fatalf("text %q", got)
	}
	checkMarks(t, h, bp, 2, 3)
	if ex := h.bm().Export(); len(ex) != 1 || ex[0].Line != 2 || ex[0].Name != "border" {
		t.Fatalf("saved bookmarks %+v", ex)
	}
	if ex := h.s.ctl.Breakpoints.Export(); len(ex) != 1 || ex[0].Line != 3 || ex[0].Condition != "x == 3" {
		t.Fatalf("saved breakpoints %+v", ex)
	}
	h.typeText("u")
	h.frame()
	checkMarks(t, h, bp, 3, 4)
}

// Editor.MoveLines (the move behind :m) of one line down and back.
func TestMoveLineDownAndUpCarriesTheMarks(t *testing.T) {
	h, bp := markUndoRig(t)
	ed := h.s.ed
	ed.MoveLines(3, 3, 4) // inx below iny
	checkMarks(t, h, bp, 3, 5)
	ed.MoveLines(4, 4, 1) // and up above lda
	checkMarks(t, h, bp, 4, 2)
	h.undo()
	checkMarks(t, h, bp, 3, 5)
	h.undo()
	checkMarks(t, h, bp, 3, 4)
}

// A multi-place edit in one undo step (as Rename Symbol makes) that deletes
// both marked lines: Undo puts the marks back on both.
func TestUndoOfAMultiPlaceEditRestoresTheMarks(t *testing.T) {
	h, bp := markUndoRig(t)
	b := h.s.doc.Buf
	h.s.ed.ReplaceSpans([]search.Replacement{
		{Start: b.LineStart(1), End: b.LineEnd(1), Text: []byte("start\tlda #2")},
		{Start: b.LineStart(2), End: b.LineStart(3), Text: nil},
		{Start: b.LineStart(3), End: b.LineStart(4), Text: nil},
	})
	if got := string(b.Bytes()); got != "\t* = $0801\nstart\tlda #2\n\tiny\n\trts\n" || b.UndoLen() != 1 {
		t.Fatalf("text %q, %d steps", got, b.UndoLen())
	}
	checkMarks(t, h, bp, 0, 0)
	h.undo()
	checkMarks(t, h, bp, 3, 4)
	h.redo()
	checkMarks(t, h, bp, 0, 0)
}

// A reload of a file changed outside that deleted the marked lines goes into
// Undo, which brings the text and the marks back.
func TestUndoOfAReloadRestoresTheMarks(t *testing.T) {
	h, bp := markUndoRig(t)
	path := filepath.Join(h.s.ws.Project.Root, "main.asm")
	extOutside(t, path, "\t* = $0801\nstart\tlda #1\n\tiny\n\trts\n")
	extFocus(h)
	if got := string(h.s.doc.Buf.Bytes()); got != "\t* = $0801\nstart\tlda #1\n\tiny\n\trts\n" {
		t.Fatalf("buffer %q", got)
	}
	checkMarks(t, h, bp, 0, 0)
	h.undo()
	if got := string(h.s.doc.Buf.Bytes()); got != markUndoSrc {
		t.Fatalf("undo %q", got)
	}
	checkMarks(t, h, bp, 3, 4)
}

// A document that was closed gets nothing back from a stash of its buffer.
func TestMarkStashOfAClosedDocumentDoesNothing(t *testing.T) {
	h, _ := markUndoRig(t)
	od := h.s.cur
	b := od.doc.Buf
	b.Edit(b.LineStart(2), b.LineStart(4), nil, buffer.Other)
	unEdit := od.unEdit
	od.unEdit = nil // as closing the tab does
	b.Undo()
	od.unEdit = unEdit
	if h.bm().Len() != 0 || h.s.ctl.Breakpoints.Len() != 0 {
		t.Fatal("a closed document got its marks back")
	}
}
