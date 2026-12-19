package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/editor/vim"
	"pagezero/internal/localhist"

	gioexp "gioui.org/x/explorer"
)

// Quit with Save all and a failing Effects save says why where the user is.
func TestUnsavedSFXSaveFailShowsReason(t *testing.T) {
	h, path := sfxRig(t)
	dir := filepath.Dir(path)
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if f, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		f.Close()
		t.Skip("folder stays writable here")
	}
	quit := false
	h.s.askUnsaved(func() { quit = true })
	answerModal(h, 0)
	if quit {
		t.Fatal("quit went on after a failed save")
	}
	if h.s.status == "" || h.s.status != h.s.mus.note {
		t.Fatalf("status %q, note %q", h.s.status, h.s.mus.note)
	}
	if n := len(h.s.toasts.list); n == 0 || h.s.toasts.list[n-1].text != h.s.status {
		t.Fatal("no toast with the reason")
	}
}

// Closing an Untitled tab with Save asks for a name and closes the tab; Cancel
// keeps it.
func TestCloseUntitledSaveClosesTab(t *testing.T) {
	h, root := saveRig(t)
	h.s.newUntitled()
	un := h.s.cur
	editDoc(t, un, "; new\n")
	g := h.s.fgroup()
	out := filepath.Join(root, "closed.asm")
	h.s.dlg.saveFile = func(string) (string, error) { return "", gioexp.ErrUserDecline }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	h.s.closeTab(g, g.active)
	answerModal(h, 0)
	h.waitFor("cancelled dialog", func() bool { return !h.s.dlg.busy })
	if h.s.tabsOf(un) != 1 || un.doc.Path != "" {
		t.Fatal("Cancel did not keep the tab")
	}
	h.s.dlg.saveFile = func(string) (string, error) { return out, nil }
	h.s.closeTab(g, g.active)
	answerModal(h, 0)
	h.waitFor("saved and closed", func() bool { return h.s.tabsOf(un) == 0 })
	if b, _ := os.ReadFile(out); string(b) != "; new\n" {
		t.Fatalf("file %q", b)
	}
}

func TestVimWqUntitledSavesAndCloses(t *testing.T) {
	h, root := saveRig(t)
	h.s.newUntitled()
	un := h.s.cur
	editDoc(t, un, "; wq\n")
	out := filepath.Join(root, "wq.asm")
	h.s.dlg.saveFile = func(string) (string, error) { return out, nil }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	g := h.s.fgroup()
	h.s.vimCommand(g, g.cur(), vim.Command{Name: "wq"})
	h.waitFor("saved and closed", func() bool { return h.s.tabsOf(un) == 0 })
	if b, _ := os.ReadFile(out); string(b) != "; wq\n" {
		t.Fatalf("file %q", b)
	}
}

// Two files with one name are told apart by the shortest folder suffix.
func TestUnsavedNamesTellSameNamesApart(t *testing.T) {
	h, root := saveRig(t)
	var paths []string
	for _, d := range []string{"src", "lib", "other/lib"} {
		p := filepath.Join(root, filepath.FromSlash(d), "main.asm")
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte("x\n"), 0o644))
		paths = append(paths, p)
		if !h.s.openPath(p) {
			t.Fatal("open")
		}
		editDoc(t, h.s.docByPath(p), "; e\n")
	}
	got := strings.Join(h.s.unsavedNames(), "|")
	for _, want := range []string{"main.asm (src)", "main.asm (lib)", "main.asm (demo/lib)"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q misses %q", got, want)
		}
	}
	if d := distinguishingSuffix(`C:\a\x\main.asm`, []string{`C:\a\y\main.asm`}); d != "x" {
		t.Errorf("windows path suffix %q", d)
	}
}

// "Don't save" keeps the discarded text in local history, and the question
// promises that only when it is kept.
func TestDontSaveKeepsTextInHistory(t *testing.T) {
	for _, off := range []bool{false, true} {
		h, root := saveRig(t)
		h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
		h.s.lh.off = off
		p := filepath.Join(root, "src", "irq.asm")
		h.s.openPath(p)
		od := h.s.docByPath(p)
		editDoc(t, od, "; lost\n")
		h.s.askUnsaved(func() {})
		kept := strings.Contains(h.s.modal.msg, "local history")
		if kept == off {
			t.Fatalf("off=%v, question %q", off, h.s.modal.msg)
		}
		answerModal(h, 1)
		h.s.histStore().Wait()
		vs := h.s.histStore().Versions(h.s.histKey(p))
		if off != (len(vs) == 0) {
			t.Fatalf("off=%v, versions %+v", off, vs)
		}
		if !off && vs[0].Action != localhist.ActionDiscard {
			t.Fatalf("action %v", vs[0].Action)
		}
	}
}

func TestCloseTabDontSaveKeepsText(t *testing.T) {
	h, root := saveRig(t)
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	p := filepath.Join(root, "src", "irq.asm")
	h.s.openPath(p)
	od := h.s.docByPath(p)
	editDoc(t, od, "; lost\n")
	g := h.s.fgroup()
	h.s.closeTab(g, g.active)
	if !strings.Contains(h.s.modal.msg, "local history") {
		t.Fatalf("question %q", h.s.modal.msg)
	}
	answerModal(h, 1)
	h.s.histStore().Wait()
	if vs := h.s.histStore().Versions(h.s.histKey(p)); len(vs) == 0 {
		t.Fatal("discarded text not kept")
	}
}

// Save All lists the names after the walk: a new tab has the name it was given.
func TestSaveAllStatusListsNewName(t *testing.T) {
	h, root := saveRig(t)
	h.s.newUntitled()
	editDoc(t, h.s.cur, "; n\n")
	out := filepath.Join(root, "named.asm")
	h.s.dlg.saveFile = func(string) (string, error) { return out, nil }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	h.s.saveAllCmd()
	h.waitFor("status", func() bool { return h.s.status == "Saved: named.asm" })
}

func TestSaveAllStatusEllipsis(t *testing.T) {
	h, root := saveRig(t)
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		p := filepath.Join(root, n+".asm")
		must(t, os.WriteFile(p, []byte("x\n"), 0o644))
		h.s.openPath(p)
		editDoc(t, h.s.docByPath(p), "; e\n")
	}
	h.s.saveAllCmd()
	if !strings.HasSuffix(h.s.status, ", …") {
		t.Fatalf("status %q", h.s.status)
	}
}

// A file with zero bytes, or a UTF-16 mark, opens read-only and a text save
// never rewrites it; the notice offers the hex tab.
func TestNotTextFileOpensReadOnly(t *testing.T) {
	cases := map[string][]byte{
		"nul.dat":   {0x00, 0x01, 0x0D, 0x0A, 0x0D, 0x05, 0xFF, 0xFE, 0x00, 0x0D},
		"u16.txt":   {0xFF, 0xFE, 'a', 0, 0x0D, 0, 0x0A, 0},
		"u16be.txt": {0xFE, 0xFF, 0, 'a'},
		"u32.txt":   {0xFF, 0xFE, 0, 0, 'a', 0, 0, 0},
	}
	for name, data := range cases {
		h, root := saveRig(t)
		p := filepath.Join(root, name)
		must(t, os.WriteFile(p, data, 0o644))
		if !h.s.openPath(p) {
			t.Fatal(name, "not opened")
		}
		od := h.s.docByPath(p)
		if od == nil || od.doc.NotText == "" || !od.doc.Buf.ReadOnly() {
			t.Fatalf("%s: not read-only text", name)
		}
		if n := len(h.s.toasts.list); n == 0 || len(h.s.toasts.list[n-1].acts) == 0 {
			t.Fatalf("%s: no notice with an action", name)
		}
		if _, err := od.doc.Buf.Edit(0, 0, []byte("x"), buffer.Other); err == nil && od.doc.Buf.Modified() {
			t.Fatalf("%s: edited", name)
		}
		h.s.saveDoc(od)
		h.s.vimCommand(h.s.fgroup(), h.s.fgroup().cur(), vim.Command{Name: "write", Bang: true})
		if b, _ := os.ReadFile(p); string(b) != string(data) {
			t.Fatalf("%s: bytes changed %x", name, b)
		}
		if err := od.doc.SaveAs(filepath.Join(root, "copy.dat")); err != document.ErrNotText {
			t.Fatalf("%s: SaveAs %v", name, err)
		}
		// the action opens the hex tab
		h.s.toasts.list[len(h.s.toasts.list)-1].acts[0].act()
		found := false
		for _, g := range h.s.groups() {
			for _, tb := range g.tabs {
				found = found || tb.bt != nil
			}
		}
		if !found {
			t.Fatalf("%s: no hex tab", name)
		}
	}
}

func TestPlainAndLatin1StayText(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("lda #1\r\n"), []byte("caf\xe9\n"), {0xEF, 0xBB, 0xBF, 'a'}} {
		if why := document.NotText(data); why != "" {
			t.Errorf("%q: %s", data, why)
		}
	}
}

// Edit > Undo and Redo follow what the shown tab can undo.
func TestEditUndoStateFollowsTab(t *testing.T) {
	h, root := saveRig(t)
	p := filepath.Join(root, "src", "irq.asm")
	h.s.openPath(p)
	od := h.s.docByPath(p)
	ok, why := h.s.cmdState("edit.undo")
	if ok || why == "" {
		t.Fatalf("empty history: %v %q", ok, why)
	}
	editDoc(t, od, "; e\n")
	if ok, _ := h.s.cmdState("edit.undo"); !ok {
		t.Fatal("undo disabled with history")
	}
	if ok, _ := h.s.cmdState("edit.redo"); ok {
		t.Fatal("redo enabled with nothing undone")
	}
	h.s.runCommand("edit.undo")
	h.frame()
	if od.doc.Buf.Modified() {
		t.Fatal("command did not undo")
	}
	if ok, _ := h.s.cmdState("edit.redo"); !ok {
		t.Fatal("redo disabled")
	}
	// a hex tab
	b := filepath.Join(root, "u.bin")
	must(t, os.WriteFile(b, []byte{1, 2, 3, 4}, 0o644))
	h.s.openBin(b, false)
	bt := h.s.fgroup().cur().bt
	if ok, _ := h.s.cmdState("edit.undo"); ok {
		t.Fatal("hex undo enabled without history")
	}
	must(t, bt.doc.Set(0, 9))
	if ok, _ := h.s.cmdState("edit.undo"); !ok {
		t.Fatal("hex undo disabled")
	}
	h.s.runCommand("edit.undo")
	if bt.doc.Modified() {
		t.Fatal("hex command did not undo")
	}
}

func TestEditUndoStateGraphicsTab(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.openGfxFile(tilesFile(t, root))
	gt := h.s.curGfx()
	if gt == nil {
		t.Fatal("no picture tab")
	}
	if ok, _ := h.s.cmdState("edit.undo"); ok {
		t.Fatal("undo enabled without a change")
	}
	h.s.fgroup().cur().view().AddChar()
	if ok, _ := h.s.cmdState("edit.undo"); !ok {
		t.Fatal("undo disabled after a change")
	}
	h.s.runCommand("edit.undo")
	if gt.ed.Modified() {
		t.Fatal("command did not undo")
	}
	if ok, _ := h.s.cmdState("edit.redo"); !ok {
		t.Fatal("redo disabled")
	}
}
