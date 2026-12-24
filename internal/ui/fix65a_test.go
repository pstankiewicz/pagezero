package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/localhist"
)

// marksBetweenRig opens main.asm with a bookmark and a conditional
// breakpoint on line 4, between lines 2 and 6 that a change will touch.
func marksBetweenRig(t *testing.T) *harness {
	t.Helper()
	h := memProject(t, "en", map[string]string{
		"main.asm": "\t* = $0801\nstart\tlda #1\n\tsta $d020\n\tinx\n\tiny\n\trts\n",
	}, "main.asm")
	h.bm().Toggle("main.asm", 4)
	h.s.ctl.Breakpoints.Toggle("main.asm", 4)
	h.s.ctl.Breakpoints.Update("main.asm", 4, func(b *ide.Breakpoint) { b.Condition = "x == 3" })
	return h
}

func checkMarksOnLine(t *testing.T, h *harness, line int) {
	t.Helper()
	if !h.bm().Has("main.asm", line) || h.bm().Len() != 1 {
		t.Fatalf("bookmarks %+v, want one on line %d", h.bm().List(), line)
	}
	b, ok := h.s.ctl.Breakpoints.Get("main.asm", line)
	if !ok || b.Condition != "x == 3" || h.s.ctl.Breakpoints.Len() != 1 {
		t.Fatalf("breakpoints %+v, want one on line %d", h.s.ctl.Breakpoints.List(), line)
	}
}

// An outside change in two places (git checkout, a formatter) keeps the marks
// on the unchanged lines between them.
func TestReloadInTwoPlacesKeepsTheMarksBetween(t *testing.T) {
	h := marksBetweenRig(t)
	path := filepath.Join(h.s.ws.Project.Root, "main.asm")
	extOutside(t, path, "\t* = $0801\nstart\tlda #2\n\tsta $d020\n\tinx\n\tiny\n\tnop\n\trts\n")
	extFocus(h)
	if got := string(h.s.doc.Buf.Bytes()); got != "\t* = $0801\nstart\tlda #2\n\tsta $d020\n\tinx\n\tiny\n\tnop\n\trts\n" {
		t.Fatalf("buffer %q", got)
	}
	checkMarksOnLine(t, h, 4)
}

// A local history restore replaces only the lines that differ.
func TestLocalHistoryRestoreKeepsTheMarksOnUnchangedLines(t *testing.T) {
	h := marksBetweenRig(t)
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	b := h.s.doc.Buf
	// Change lines 2 and 6, save again.
	b.Edit(b.LineStart(5), b.LineEnd(5), []byte("\tnop"), 0)
	b.Edit(b.LineStart(1), b.LineEnd(1), []byte("start\tlda #9"), 0)
	h.s.runCommand(ide.CmdFileSave)
	h.s.histStore().Wait()
	checkMarksOnLine(t, h, 4)
	h.s.runCommand(ide.CmdFileLocalHistory)
	h.waitFor("versions", func() bool { h.frame(); return h.s.lh.p.loaded && len(h.s.lh.p.vers) == 1 })
	h.waitFor("content", func() bool { h.frame(); return h.s.historyReason() == "" })
	h.s.runCommand(ide.CmdLocalHistoryRestore)
	h.frame()
	if got := string(b.Bytes()); got != "\t* = $0801\nstart\tlda #1\n\tsta $d020\n\tinx\n\tiny\n\trts\n" {
		t.Fatalf("restored %q", got)
	}
	checkMarksOnLine(t, h, 4)
}

// Rename Symbol with uses on lines 2 and 6 keeps the marks on line 4.
func TestRenameInTwoPlacesKeepsTheMarksBetween(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm": "\t* = $0801\nstart\tjsr util\n\tnop\n\tinx\n\tiny\n\tjsr util\n\trts\nutil\trts\n",
	}, "main.asm")
	h.waitSymbols()
	h.bm().Toggle("main.asm", 4)
	h.s.ctl.Breakpoints.Toggle("main.asm", 4)
	h.s.ctl.Breakpoints.Update("main.asm", 4, func(b *ide.Breakpoint) { b.Condition = "x == 3" })
	h.at("util")
	h.rename("helper")
	if h.s.modal != nil {
		h.s.answerModal(0)
	}
	h.frame()
	if got := string(h.s.doc.Buf.Bytes()); got != "\t* = $0801\nstart\tjsr helper\n\tnop\n\tinx\n\tiny\n\tjsr helper\n\trts\nhelper\trts\n" {
		t.Fatalf("buffer %q, status %q", got, h.s.status)
	}
	checkMarksOnLine(t, h, 4)
}
