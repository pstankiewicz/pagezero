package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"os"
	"pagezero/internal/ide"
	"path/filepath"
	"strings"
	"testing"
)

func renameUI(t *testing.T) *harness {
	h := memProject(t, "en", map[string]string{
		"main.asm":     "\t* = $0801\nstart\tjsr util ; util here\r\n\tjsr shared\n\t.text \"util\"\n\t.include \"lib/util.asm\"\n",
		"lib/util.asm": "util\tjsr shared\r\n\trts\r\nshared\trts\r\n",
	}, "main.asm")
	h.waitSymbols()
	return h
}

// rename runs the whole flow for the name at the caret.
func (h *harness) rename(newName string) {
	h.t.Helper()
	h.s.askRename()
	h.waitFor("the new-name strip", func() bool { return h.s.gfx.ask != nil || !strings.Contains(h.s.status, "Looking") })
	if h.s.gfx.ask == nil {
		h.t.Fatalf("no strip, status %q", h.s.status)
	}
	if got := h.s.gfx.ask.ed.Text(); got == "" {
		h.t.Error("the strip is not filled with the old name")
	}
	submit := h.s.gfx.ask.submit
	h.s.closeAsk()
	submit(newName)
	h.waitFor("the confirmation", func() bool { return h.s.modal != nil || h.s.status != "" && !strings.Contains(h.s.status, "Looking") })
}

func TestRenameSymbolAcrossFilesAndUndo(t *testing.T) {
	h := renameUI(t)
	root := h.s.ws.Project.Root
	h.at("util")
	h.rename("helper")
	if h.s.modal == nil || !strings.Contains(h.s.modal.msg, "2 uses in 2 files") {
		t.Fatalf("modal %+v status %q", h.s.modal, h.s.status)
	}
	h.s.answerModal(0)
	h.frame()
	text := string(h.s.doc.Buf.Bytes())
	if !strings.Contains(text, "jsr helper ; util here") || !strings.Contains(text, "\"util\"") {
		t.Errorf("open buffer: %q", text)
	}
	b, _ := os.ReadFile(filepath.Join(root, "lib/util.asm"))
	if string(b) != "helper\tjsr shared\r\n\trts\r\nshared\trts\r\n" {
		t.Errorf("closed file: %q", b)
	}
	if !strings.Contains(h.s.status, "Renamed util to helper: 2 uses in 2 files") {
		t.Errorf("status %q", h.s.status)
	}
	// One undo step brings the buffer back.
	before := h.s.doc.Buf.UndoLen()
	h.s.doc.Buf.Undo()
	if h.s.doc.Buf.UndoLen() != before-1 || !strings.Contains(string(h.s.doc.Buf.Bytes()), "jsr util ; util here") {
		t.Errorf("undo: %q", h.s.doc.Buf.Bytes())
	}
}

func TestRenameSymbolRefusals(t *testing.T) {
	h := renameUI(t)
	h.at("shared")
	h.s.askRename()
	h.waitFor("the name strip", func() bool { return h.s.gfx.ask != nil })
	submit := h.s.gfx.ask.submit
	h.s.closeAsk()
	submit("start")
	h.waitFor("the refusal", func() bool { return strings.Contains(h.s.status, "already used") })
	if h.s.modal != nil {
		t.Error("a refused rename opened the confirmation")
	}
}

func TestRenameKeyIsOnlyLiveInTheEditor(t *testing.T) {
	h := renameUI(t)
	has := func(fs []event.Filter) bool {
		for _, f := range fs {
			if kf, ok := f.(key.Filter); ok && kf.Name == key.NameF2 && kf.Required == 0 {
				return true
			}
		}
		return false
	}
	gtx := layout.Context{Source: h.router.Source()}
	h.s.focus = true
	h.frame()
	h.frame()
	if o := h.s.focusedKeyOwner(gtx); o != nil && !has(h.s.withoutOwnedKeys(h.s.filters, o)) || !has(h.s.filters) {
		t.Fatal("F2 is not the window's while the editor has the keyboard")
	}
	h.s.exp.focusReq = true
	h.frame()
	o := h.s.focusedKeyOwner(gtx)
	if o == nil || has(h.s.withoutOwnedKeys(h.s.filters, o)) {
		t.Error("F2 belongs to the window while the tree has the keyboard")
	}
	// Nothing focused: Rename Symbol has no caret to act on.
	h.s.focus = false
	gtx.Execute(key.FocusCmd{})
	h.frame()
	if gtx.Source.Focused(&h.s.exp.tag) || gtx.Source.Focused(h.s.ed) {
		t.Fatal("the focus was not cleared")
	}
	if o := h.s.focusedKeyOwner(gtx); o == nil || has(h.s.withoutOwnedKeys(h.s.filters, o)) {
		t.Error("F2 belongs to the window while nothing has the keyboard")
	}
}

// The confirmation lists the uses, with the name marked, and caps the list.
func TestRenameConfirmListsUses(t *testing.T) {
	h := renameUI(t)
	h.at("util")
	h.rename("helper")
	m := h.s.modal
	if m == nil || len(m.rows) != 2 {
		t.Fatalf("modal %+v", m)
	}
	r := m.rows[0]
	if r.prefix != "main.asm:2  " || r.text[r.hl[0]:r.hl[1]] != "util" {
		t.Errorf("row %+v", r)
	}
	h.frame() // the list draws
	m.top = 99
	h.frame()
	if m.top != 0 {
		t.Errorf("top %d", m.top)
	}
	h.s.cancelModal()
}

func TestRenameRowsCapped(t *testing.T) {
	h := renameUI(t)
	p := &ide.RenamePlan{Old: "a", New: "b"}
	for i := 0; i < 250; i++ {
		p.Refs = append(p.Refs, ide.WordRef{File: "x.asm", Line: i, Text: "lda a"})
	}
	rows := h.s.renameRows(p)
	if len(rows) != renamePreviewMax+1 || !strings.Contains(rows[renamePreviewMax].text, "50 more") {
		t.Fatalf("%d rows, last %+v", len(rows), rows[len(rows)-1])
	}
	if wordIndex("lda alpha,a", "a") != 10 || wordIndex("xa", "a") != -1 {
		t.Error("wordIndex")
	}
}

func TestRenameUndoRestoresClosedFiles(t *testing.T) {
	h := renameUI(t)
	root := h.s.ws.Project.Root
	h.at("util")
	h.rename("helper")
	h.s.answerModal(0)
	h.frame()
	if !h.s.bulkUndoAvailable() {
		t.Fatal("no undo after the rename")
	}
	h.s.runCommand(ide.CmdEditUndoBulk)
	b, _ := os.ReadFile(filepath.Join(root, "lib/util.asm"))
	if string(b) != "util\tjsr shared\r\n\trts\r\nshared\trts\r\n" {
		t.Errorf("closed file after undo: %q", b)
	}
	if !strings.Contains(string(h.s.doc.Buf.Bytes()), "jsr util ; util here") {
		t.Errorf("buffer after undo: %q", h.s.doc.Buf.Bytes())
	}
}

func TestRenameLocalLabel(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm": "a\tldx #1\n.loop\tdex\n\tbne .loop\n\trts\nb\tldx #2\n.loop\tdex\n\tbne .loop\n\trts\n",
	}, "main.asm")
	h.waitSymbols()
	h.at("bne .loop") // the first routine
	h.s.ed.SetCaret(h.s.ed.CaretOffset() + 5)
	h.frame()
	h.rename("again")
	if h.s.modal == nil {
		t.Fatalf("no confirmation, status %q", h.s.status)
	}
	h.s.answerModal(0)
	got := string(h.s.doc.Buf.Bytes())
	if !strings.Contains(got, ".again\tdex\n\tbne .again\n\trts\nb") || strings.Count(got, ".loop") != 2 {
		t.Errorf("text %q", got)
	}
}

func TestRenameKeyWithoutFnOnAMac(t *testing.T) {
	for _, preset := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		km, _ := ide.PresetFor(preset, true)
		keys := km.Keys(ide.CmdEditRename)
		if len(keys) < 2 || keys[0].Modifiers&key.ModCommand == 0 {
			t.Errorf("%s: Rename Symbol on a Mac must lead with a Cmd key: %+v", preset, keys)
		}
	}
}

func TestRenameBasicX16AndBASIC65(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "#dialect x16\n10 let count=$ff:print count\n"}, "main.bas")
	h.waitSymbols()
	h.at("count=")
	h.rename("qq")
	if h.s.modal == nil || !strings.Contains(h.s.modal.msg, "2 uses in 1 file") {
		t.Fatalf("x16: modal %+v status %q", h.s.modal, h.s.status)
	}
	h = memProject(t, "en", map[string]string{"main.bas": "#dialect basic65\n10 let scare=1:sc=2\n"}, "main.bas")
	h.waitSymbols()
	h.at("sc=")
	h.s.askRename()
	h.waitFor("the refusal", func() bool { return h.s.status != "" && !strings.Contains(h.s.status, "Looking") })
	if h.s.gfx.ask != nil || h.s.modal != nil || !strings.Contains(h.s.status, "BASIC 65") {
		t.Errorf("basic65: modal %v status %q", h.s.modal, h.s.status)
	}
	// The refusal is a toast with the Replace in Files way out.
	var tt *toast
	for _, x := range h.s.toasts.list {
		if x.key == "rename_refused" {
			tt = x
		}
	}
	if tt == nil || len(tt.acts) == 0 {
		t.Errorf("basic65: refusal toast %+v", tt)
	}
}

func basicRenameUI(t *testing.T) *harness {
	h := memProject(t, "en", map[string]string{
		"main.bas": "10 FORI=1TO3:SC=SC+I:NEXTI\r\n20 PRINT SCARE;SC$;\"SC\"\r\n",
		"lib.bas":  "10 SC=2\n",
	}, "main.bas")
	h.waitSymbols()
	return h
}

func TestRenameBasicVariableAcrossFilesAndUndo(t *testing.T) {
	h := basicRenameUI(t)
	root := h.s.ws.Project.Root
	h.at("SC=SC")
	h.rename("TT")
	if h.s.modal == nil || !strings.Contains(h.s.modal.msg, "4 uses in 2 files") || !strings.Contains(h.s.modal.msg, "SCARE") {
		t.Fatalf("modal %+v status %q", h.s.modal, h.s.status)
	}
	h.s.answerModal(0)
	h.frame()
	want := "10 FORI=1TO3:TT=TT+I:NEXTI\n20 PRINT TT;SC$;\"SC\"\n"
	if got := string(h.s.doc.Buf.Bytes()); got != want {
		t.Errorf("open buffer: %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "lib.bas")); string(b) != "10 TT=2\n" {
		t.Errorf("closed file: %q", b)
	}
	if !h.s.bulkUndoAvailable() {
		t.Fatal("no undo after the rename")
	}
	h.s.runCommand(ide.CmdEditUndoBulk)
	if b, _ := os.ReadFile(filepath.Join(root, "lib.bas")); string(b) != "10 SC=2\n" {
		t.Errorf("closed file after undo: %q", b)
	}
	if !strings.Contains(string(h.s.doc.Buf.Bytes()), "SC=SC+I") {
		t.Errorf("buffer after undo: %q", h.s.doc.Buf.Bytes())
	}
}

func TestRenameBasicRefusals(t *testing.T) {
	h := basicRenameUI(t)
	h.at("SC=SC")
	h.rename("PRINTX")
	if h.s.modal != nil || !strings.Contains(h.s.status, "keyword") {
		t.Errorf("keyword: modal %v status %q", h.s.modal, h.s.status)
	}
	// The New-name strip is open again with the typed name and the reason.
	if a := h.s.gfx.ask; a == nil || a.ed.Text() != "PRINTX" || !strings.Contains(a.hint, "keyword") {
		t.Errorf("keyword: strip not kept open with the reason: %+v", a)
	}
	h.s.closeAsk()
	h.s.status = ""
	h.rename("I")
	if h.s.modal != nil || !strings.Contains(h.s.status, "already used") {
		t.Errorf("collision: modal %v status %q", h.s.modal, h.s.status)
	}
	h.s.closeAsk()
	h.s.status = ""
	h.at("PRINT")
	h.s.askRename()
	h.waitFor("the refusal", func() bool { return h.s.status != "" && !strings.Contains(h.s.status, "Looking") })
	if h.s.gfx.ask != nil || !strings.Contains(h.s.status, "variable name") {
		t.Errorf("keyword at caret: status %q", h.s.status)
	}
}
