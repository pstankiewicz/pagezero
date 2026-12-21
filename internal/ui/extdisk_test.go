package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/editor/buffer"
)

// extRig opens one file in a window.
func extRig(t *testing.T, text string) (*harness, *openDoc, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "inc.asm")
	must(t, os.WriteFile(path, []byte(text), 0o644))
	h := newHarness(t, path, nil)
	if len(h.s.docs) == 0 {
		t.Fatal("no document")
	}
	return h, h.s.docs[0], path
}

// extOutside writes a file as another program would, with a newer mtime.
func extOutside(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.WriteFile(path, []byte(text), 0o644))
	later := time.Now().Add(time.Minute)
	must(t, os.Chtimes(path, later, later))
}

// extFocus runs the focus check and takes its result in.
func extFocus(h *harness) {
	h.t.Helper()
	h.s.extCheckAll()
	h.waitFor("the outside check", func() bool { return !h.s.ext.busy })
}

func TestExtCleanTabReloadsKeepingEditsOut(t *testing.T) {
	h, od, path := extRig(t, "one\ntwo\nthree\n")
	extOutside(t, path, "one\n2\nthree\nfour\n")
	extFocus(h)
	if got := string(od.doc.Buf.Bytes()); got != "one\n2\nthree\nfour\n" {
		t.Fatalf("buffer %q", got)
	}
	if od.doc.Buf.Modified() {
		t.Fatal("a reloaded tab is not modified")
	}
	if !strings.Contains(h.s.status, "reloaded") {
		t.Fatalf("status %q", h.s.status)
	}
	// a second check finds nothing to do
	h.s.status = ""
	extFocus(h)
	if h.s.status != "" {
		t.Fatalf("second check said %q", h.s.status)
	}
}

func TestExtDirtyTabAsksAndKeepMineSaves(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	extFocus(h)
	tt := h.s.toastByKey("ext:" + path)
	if tt == nil || len(tt.acts) != 2 {
		t.Fatalf("toast %+v", tt)
	}
	if got := string(od.doc.Buf.Bytes()); got != "; mine\none\n" {
		t.Fatalf("buffer changed: %q", got)
	}
	// no second toast for the same outside version
	h.s.dropToastKey("ext:" + path)
	extFocus(h)
	if h.s.toastByKey("ext:"+path) != nil {
		t.Fatal("toast shown twice")
	}
	// Keep mine, then Save, writes without a question
	tt.acts[1].act()
	if !h.s.saveDoc(od) || h.s.modal != nil {
		t.Fatalf("save after keep: modal %v", h.s.modal != nil)
	}
	if b, _ := os.ReadFile(path); string(b) != "; mine\none\n" {
		t.Fatalf("disk %q", b)
	}
}

func TestExtDirtyTabReloadLosesEdits(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	extFocus(h)
	tt := h.s.toastByKey("ext:" + path)
	if tt == nil {
		t.Fatal("no toast")
	}
	tt.acts[0].act()
	if got := string(od.doc.Buf.Bytes()); got != "theirs\n" || od.doc.Buf.Modified() {
		t.Fatalf("buffer %q modified %v", got, od.doc.Buf.Modified())
	}
}

func TestExtDeleteThenSaveAsks(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	must(t, os.Remove(path))
	extFocus(h)
	if !od.ext.gone {
		t.Fatal("tab not marked gone")
	}
	if title := h.s.tabTitle(h.s.fgroup().cur()); !strings.Contains(title, "deleted") {
		t.Fatalf("title %q", title)
	}
	_, err := od.doc.Buf.Edit(0, 0, []byte("x"), buffer.Other)
	must(t, err)
	if h.s.saveDoc(od) {
		t.Fatal("saved silently")
	}
	if h.s.modal == nil || !strings.Contains(h.s.modal.msg, "new file") {
		t.Fatalf("modal %+v", h.s.modal)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("file recreated before the answer")
	}
	h.s.modal.btns[0].act()
	if b, _ := os.ReadFile(path); string(b) != "xone\n" {
		t.Fatalf("disk %q", b)
	}
	if od.ext.gone {
		t.Fatal("still gone")
	}
}

func TestExtRenameOutsideMarksTab(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	must(t, os.Rename(path, filepath.Join(filepath.Dir(path), "inc2.asm")))
	extFocus(h)
	if !od.ext.gone {
		t.Fatal("tab not marked")
	}
	h.s.saveDoc(od)
	if h.s.modal == nil {
		t.Fatal("Save did not ask")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("old name recreated")
	}
}

func TestExtSaveOverNewerFileAsks(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n") // no focus check ran
	if h.s.saveDoc(od) {
		t.Fatal("saved over a newer file")
	}
	if h.s.modal == nil {
		t.Fatal("no question")
	}
	if b, _ := os.ReadFile(path); string(b) != "theirs\n" {
		t.Fatalf("disk %q", b)
	}
	// Cancel leaves everything as it is; Overwrite writes.
	h.s.modal = nil // Cancel only closes the box
	if b, _ := os.ReadFile(path); string(b) != "theirs\n" {
		t.Fatalf("disk after cancel %q", b)
	}
	h.s.saveDoc(od)
	h.s.modal.btns[1].act()
	h.s.modal = nil
	if b, _ := os.ReadFile(path); string(b) != "; mine\none\n" {
		t.Fatalf("disk after overwrite %q", b)
	}
}

func TestExtOwnSaveIsNotAnOutsideChange(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("a"), buffer.Other)
	must(t, err)
	if !h.s.saveDoc(od) {
		t.Fatal("save refused")
	}
	extFocus(h)
	if h.s.toastByKey("ext:"+path) != nil || h.s.modal != nil || od.ext.gone {
		t.Fatal("own save looked like an outside change")
	}
	if !h.s.saveDoc(od) && h.s.modal != nil {
		t.Fatal("second save asked")
	}
}

// An idle window with open files draws nothing and wakes nobody: the check
// runs on focus only.
func TestExtIdleAsksForNoFrame(t *testing.T) {
	h, _, _ := extRig(t, "one\n")
	h.router.WakeupTime()
	time.Sleep(100 * time.Millisecond)
	h.frame()
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a frame is due in an idle window")
	}
	if h.s.ext.busy {
		t.Fatal("a check ran without a focus event")
	}
}

// After a delete the flow list still names the file; opening it says so,
// with the project-relative name and a next step, and the list is marked to
// be built again.
func TestFlowOpenAfterDeleteExplainsAndMarksStale(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm":     "start\n\tnop\n",
		"lib/util.asm": "util\n\trts\n",
	}, "main.asm")
	s := h.s
	root := s.ws.Project.Root
	fillHolders(s, root, "lib/util.asm")
	s.flow.sel = 0
	must(t, os.RemoveAll(filepath.Join(root, "lib")))
	s.staleAfterDelete()
	if !s.flow.dirty || !s.xray.dirty {
		t.Fatalf("flow dirty %v xray dirty %v", s.flow.dirty, s.xray.dirty)
	}
	s.flowOpen(0)
	if !strings.Contains(s.status, "lib/util.asm") || !strings.Contains(s.status, "Build again") || strings.Contains(s.status, root) {
		t.Fatalf("status %q", s.status)
	}
}

// An undo history trimmed for size shifts the indexes of its steps; the mark
// of the last reload must shift with it, or a save asks about undoing past a
// reload that nobody undid.
func TestExtReloadMarkSurvivesUndoTrim(t *testing.T) {
	h, od, path := extRig(t, "one\ntwo\n")
	b := od.doc.Buf
	for i := 0; i < 20; i++ {
		b.Edit(b.Len(), b.Len(), []byte("x"), buffer.Other)
	}
	b.MarkSaved()
	extOutside(t, path, "one\n2\n")
	extFocus(h)
	if od.reloadAt == 0 {
		t.Fatal("the reload left no mark")
	}
	big := []byte(strings.Repeat("y", 8<<20))
	for i := 0; i < 10; i++ {
		b.Edit(b.Len(), b.Len(), big, buffer.Other)
	}
	if b.UndoPos() == b.UndoLen() {
		t.Fatal("the history was not trimmed; the test proves nothing")
	}
	if b.UndoLen() >= od.reloadAt {
		t.Fatalf("history %d steps is not below the old mark %d; the test proves nothing", b.UndoLen(), od.reloadAt)
	}
	if h.s.saveAsks(od) {
		t.Fatal("a save asked about undo although nothing was undone past the reload")
	}
}
