package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/vim"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/source"
	"pagezero/internal/ide"
	"pagezero/internal/localhist"
)

// ---- reload decides "not text" again (audit 28 A, BUG 1 and PROBLEM 1) ----

func TestReloadTextTurnedBinaryIsReadOnlyAndKeepsBytes(t *testing.T) {
	h, od, path := extRig(t, "a\r\nb\r\n")
	bin := []byte{'A', 'B', 0, 0x0D, 0x0A, 'C', 0x0D, 'D', 0, 1, 0x0A}
	extOutside(t, path, string(bin))
	extFocus(h)
	if od.doc.NotText == "" || !od.doc.Buf.ReadOnly() {
		t.Fatalf("not marked: NotText %q readonly %v", od.doc.NotText, od.doc.Buf.ReadOnly())
	}
	if strings.Contains(h.s.status, "reloaded") || h.s.status == "" {
		t.Fatalf("status %q", h.s.status)
	}
	if _, err := od.doc.Buf.Edit(0, 0, []byte("x"), buffer.Other); err == nil && od.doc.Buf.Modified() {
		t.Fatal("edited")
	}
	h.s.saveDoc(od)
	if got, _ := os.ReadFile(path); !bytes.Equal(got, bin) {
		t.Fatalf("bytes rewritten: %x", got)
	}
	// the UTF-16 case, through the app-write reload
	u16 := []byte{0xFF, 0xFE, 'a', 0, '\r', 0, '\n', 0}
	must(t, os.WriteFile(path, u16, 0o644))
	h.s.docReloaded(path)
	if od.doc.NotText != "utf16" {
		t.Fatalf("NotText %q", od.doc.NotText)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, u16) {
		t.Fatal("bytes rewritten")
	}
}

func TestReloadNonTextTabFollowsTheDisk(t *testing.T) {
	h, root := saveRig(t)
	p := filepath.Join(root, "b.dat")
	must(t, os.WriteFile(p, []byte{'a', 0, 'b', '\n'}, 0o644))
	h.s.openPath(p)
	od := h.s.docByPath(p)
	if od.doc.NotText == "" {
		t.Fatal("opened as text")
	}
	// other binary bytes: the tab shows them and stays read-only
	extOutside(t, p, "c\x00d\n")
	extFocus(h)
	if got := string(od.doc.Buf.Bytes()); got != "c\x00d\n" || od.doc.NotText == "" {
		t.Fatalf("stale tab: %q / %q", got, od.doc.NotText)
	}
	// text: the tab is editable again and says reloaded
	extOutside(t, p, "hello\n")
	extFocus(h)
	if od.doc.NotText != "" || od.doc.Buf.ReadOnly() || string(od.doc.Buf.Bytes()) != "hello\n" {
		t.Fatalf("not text again: %q %q ro=%v", od.doc.NotText, od.doc.Buf.Bytes(), od.doc.Buf.ReadOnly())
	}
	if !strings.Contains(h.s.status, "reloaded") {
		t.Fatalf("status %q", h.s.status)
	}
	editDoc(t, od, "x")
	if !h.s.saveDoc(od) {
		t.Fatalf("save: %q", h.s.status)
	}
	if got, _ := os.ReadFile(p); string(got) != "xhello\n" {
		t.Fatalf("file %q", got)
	}
	// and ":e!" follows too
	must(t, os.WriteFile(p, []byte{'z', 0, '\n'}, 0o644))
	g := h.s.fgroup()
	h.s.vimCommand(g, g.cur(), vim.Command{Name: "edit", Bang: true})
	if od.doc.NotText == "" || !od.doc.Buf.ReadOnly() || string(od.doc.Buf.Bytes()) != "z\x00\n" {
		t.Fatalf(":e! left %q %q", od.doc.NotText, od.doc.Buf.Bytes())
	}
}

// ---- the non-text tab refuses every copy and says so (PROBLEM 4, PROPOSALS 1, 2) ----

func TestNotTextTabRefusesWriteCopiesAndDisablesSave(t *testing.T) {
	h, root := saveRig(t)
	p := filepath.Join(root, "b.dat")
	data := []byte{'a', 0, 'b', 0x0D, 0x0A, 'c', 0x0D, 'd', 0x0A}
	must(t, os.WriteFile(p, data, 0o644))
	h.s.openPath(p)
	g := h.s.fgroup()
	for _, c := range []vim.Command{{Name: "write", Args: "copy.dat"}, {Name: "saveas", Args: "copy2.dat"}} {
		h.s.status = ""
		h.s.vimCommand(g, g.cur(), c)
		if h.s.status == "" || strings.Contains(h.s.status, "document:") || !strings.Contains(h.s.status, "b.dat") {
			t.Fatalf("%s: status %q", c.Name, h.s.status)
		}
	}
	for _, n := range []string{"copy.dat", "copy2.dat"} {
		if _, err := os.Stat(filepath.Join(root, n)); err == nil {
			t.Fatalf("%s was written", n)
		}
	}
	for _, c := range []ide.Command{ide.CmdFileSave, ide.CmdFileSaveAs} {
		if on, _ := h.s.cmdState(c); on {
			t.Fatalf("%s enabled", c)
		}
		if r := h.s.cmdDisabledReason(c); r != h.s.tr.T("why_notext_save") {
			t.Fatalf("%s reason %q", c, r)
		}
	}
	// :wq on the unchanged tab quits
	h.s.vimCommand(g, g.cur(), vim.Command{Name: "wq"})
	if h.s.docByPath(p) != nil {
		t.Fatal(":wq did not close the non-text tab")
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, data) {
		t.Fatal("bytes changed")
	}
}

// ---- Save All carries on after a question (PROBLEM 3) ----

func TestSaveAllCmdContinuesAfterReadOnlyQuestion(t *testing.T) {
	h, root := saveRig(t)
	a, b := filepath.Join(root, "src", "a1.asm"), filepath.Join(root, "src", "b1.asm")
	must(t, os.WriteFile(a, []byte("x\n"), 0o444))
	must(t, os.WriteFile(b, []byte("y\n"), 0o644))
	h.s.openPath(a)
	h.s.openPath(b)
	editDoc(t, h.s.docByPath(a), "; a\n")
	editDoc(t, h.s.docByPath(b), "; b\n")
	h.s.saveAllCmd()
	if h.s.modal == nil {
		t.Fatal("no read-only question")
	}
	if strings.Contains(h.s.status, "Saved") && strings.Contains(h.s.status, "b1") {
		t.Fatalf("status lists an unsaved file: %q", h.s.status)
	}
	answerModal(h, 0)
	for _, f := range []string{a, b} {
		got, _ := os.ReadFile(f)
		if !strings.HasPrefix(string(got), "; ") {
			t.Fatalf("%s not saved: %q", f, got)
		}
	}
	if h.s.modal != nil || !strings.Contains(h.s.status, "a1.asm") || !strings.Contains(h.s.status, "b1.asm") {
		t.Fatalf("status %q", h.s.status)
	}
}

// ---- the Effects bank (BUG 2, PROBLEM 2, PROPOSAL 4) ----

func sfxBadRig(t *testing.T, content string) (*harness, string) {
	t.Helper()
	h, root := saveRig(t)
	p := filepath.Join(root, filepath.FromSlash(sfxFileRel))
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, []byte(content), 0o644))
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	h.s.openMusic(musicTabSFX)
	f := &h.s.mus.sfx
	f.bank.Effects[0].Volume = 3
	h.s.sfxChanged()
	return h, p
}

func TestSFXUnparseableFileIsNeverReplacedSilently(t *testing.T) {
	const bad = "this is = not [ sfx\n"
	h, p := sfxBadRig(t, bad)
	if !h.s.mus.sfx.bad {
		t.Fatal("the file was taken as good")
	}
	for name, run := range map[string]func() bool{
		"save all": h.s.saveAll,
		"build":    func() bool { return h.s.saveAllThen(func() {}) },
	} {
		if run() || h.s.modal == nil {
			t.Fatalf("%s: wrote without a question", name)
		}
		if got, _ := os.ReadFile(p); string(got) != bad {
			t.Fatalf("%s: file replaced: %q", name, got)
		}
		h.s.modal = nil // Cancel
	}
	if got, _ := os.ReadFile(p); string(got) != bad {
		t.Fatal("cancel replaced the file")
	}
	// Replace: the file is written and the old one is in the history
	h.s.saveAll()
	answerModal(h, 0)
	h.s.histStore().Wait()
	got, _ := os.ReadFile(p)
	if !strings.Contains(string(got), "pagezero-sfx") {
		t.Fatalf("not replaced: %q", got)
	}
	if vs := h.s.histStore().Versions(h.s.histKey(p)); len(vs) == 0 {
		t.Fatal("old file not in the local history")
	}
	if h.s.mus.sfx.dirty || h.s.mus.sfx.bad {
		t.Fatal("still dirty or bad")
	}
}

func TestSFXQuitSaveAllAsksForBadFileAndContinues(t *testing.T) {
	h, p := sfxBadRig(t, "oops\n")
	quit := false
	h.s.askUnsaved(func() { quit = true })
	answerModal(h, 0) // Save all
	if quit || h.s.modal == nil {
		t.Fatal("quit went on without the replace question")
	}
	answerModal(h, 0) // Replace
	if !quit {
		t.Fatal("quit did not continue after Replace")
	}
	if got, _ := os.ReadFile(p); !strings.Contains(string(got), "pagezero-sfx") {
		t.Fatalf("file %q", got)
	}
}

func TestSFXSaveAsksReadOnlyOutsideChangeAndKeepsEOL(t *testing.T) {
	h, p := sfxBadRig(t, "")
	must(t, os.Remove(p))
	h.s.sfxReloadFile()
	h.s.mus.sfx.bank.Effects[0].Volume = 4
	h.s.sfxChanged()
	// the focused source is CRLF; the project and the new file are LF
	editDoc(t, h.s.cur, "")
	h.s.sfxSave()
	if got, _ := os.ReadFile(p); bytes.Contains(got, []byte("\r")) || len(got) == 0 {
		t.Fatalf("new file: %q", got)
	}
	// read-only: one question
	must(t, os.Chmod(p, 0o444))
	h.s.mus.sfx.bank.Effects[0].Volume = 5
	h.s.sfxChanged()
	h.s.sfxSave()
	if h.s.modal == nil {
		t.Fatal("no read-only question")
	}
	answerModal(h, 0)
	if h.s.mus.sfx.dirty {
		t.Fatal("not saved after yes")
	}
	must(t, os.Chmod(p, 0o644))
	// changed outside since the load: a question
	h.s.mus.sfx.bank.Effects[0].Volume = 6
	h.s.sfxChanged()
	extOutside(t, p, strings.ReplaceAll(string(mustRead(t, p)), "\n", "\r\n"))
	if h.s.mus.note == "" {
		t.Fatal("expected the earlier Saved note")
	}
	h.s.sfxSave()
	if h.s.modal == nil {
		t.Fatal("no question for the changed file")
	}
	if h.s.mus.note != "" {
		t.Fatalf("stale note beside the question: %q", h.s.mus.note)
	}
	answerModal(h, 2-1) // Save anyway
	got := mustRead(t, p)
	if !bytes.Contains(got, []byte("\r\n")) {
		t.Fatalf("the file's own CRLF was not kept: %q", got)
	}
	if h.s.mus.sfx.dirty {
		t.Fatal("still dirty")
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	must(t, err)
	return b
}

func TestSFXCleanBankFollowsOutsideChange(t *testing.T) {
	h, p := sfxBadRig(t, "")
	must(t, os.Remove(p))
	h.s.sfxReloadFile()
	h.s.sfxSave()
	h.s.mus.sfx.bank.Effects[0].Name = "mine"
	h.s.sfxChanged()
	h.s.sfxSave()
	other := strings.ReplaceAll(string(mustRead(t, p)), "mine", "theirs")
	extOutside(t, p, other)
	extFocus(h)
	if h.s.mus.sfx.bank.Effects[0].Name != "theirs" {
		t.Fatalf("bank not reloaded: %q", h.s.mus.sfx.bank.Effects[0].Name)
	}
}

// ---- !binary range tab (PROBLEM 5) ----

func TestGfxBinaryRangeAsksReadOnlyAndKeepsHistory(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "* = $0801\nspr\n\t!binary \"spr.bin\",64\n",
		"spr.bin":       strings.Repeat("A", 64), // text-like, so the history takes it
	})
	spr := filepath.Join(root, "spr.bin")
	must(t, os.Chmod(spr, 0o444))
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	text := string(h.s.doc.Buf.Bytes())
	h.s.ed.SetCaret(strings.Index(text, "!binary") + 3)
	h.s.editAtCaret()
	tab := h.s.curGfx()
	if tab == nil || tab.bin == nil {
		t.Fatalf("no range tab; status %q", h.s.status)
	}
	ss := tab.ed.Model().(*gfx.SpriteSet)
	must(t, tab.ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, 1) }))
	if h.s.modal == nil {
		t.Fatal("no read-only question")
	}
	if got := mustRead(t, spr); got[0] != 'A' {
		t.Fatal("written before the answer")
	}
	if !tab.ed.Modified() || !(gfxWork{h.s, tab}).Dirty() {
		t.Fatal("the waiting change is not unsaved work")
	}
	answerModal(h, 0)
	if got := mustRead(t, spr); got[0] == 'A' || tab.ed.Modified() {
		t.Fatalf("not written after yes: %x modified %v", got[0], tab.ed.Modified())
	}
	h.s.histStore().Wait()
	if vs := h.s.histStore().Versions(h.s.histKey(spr)); len(vs) == 0 {
		t.Fatal("no history copy of the file")
	}
	// the next stroke writes with no question
	before := mustRead(t, spr)[0]
	must(t, tab.ed.Edit(func() error { return ss.Sprite(0).Set(2, 0, 1) }))
	if h.s.modal != nil || mustRead(t, spr)[0] == before {
		t.Fatalf("asked twice or not written: %x", mustRead(t, spr)[0])
	}
	_ = source.BinaryRef{}
}

// ---- one file, one tab (PROPOSAL 3) ----

func TestOpenBinOnLinkAndTargetIsOneTab(t *testing.T) {
	h, dir := binRig(t)
	real, link := filepath.Join(dir, "real.bin"), filepath.Join(dir, "link.bin")
	must(t, os.WriteFile(real, []byte{1, 2, 3, 4}, 0o644))
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	a := openHexTab(t, h, real)
	h.s.openBin(link, false)
	n := 0
	for _, g := range h.s.groups() {
		for _, x := range g.tabs {
			if x.bt != nil {
				n++
			}
		}
	}
	if n != 1 || a == nil {
		t.Fatalf("%d hex tabs", n)
	}
	cs := filepath.Join(dir, "c.64c")
	writeCharset(t, cs)
	if err := os.Symlink(cs, filepath.Join(dir, "d.64c")); err != nil {
		t.Skip(err)
	}
	openGfxTab(t, h, cs)
	h.s.openGfxFile(filepath.Join(dir, "d.64c"))
	if len(h.s.gfx.tabs) != 1 {
		t.Fatalf("%d graphics tabs", len(h.s.gfx.tabs))
	}
}

// ---- Reload from Disk (PROPOSAL 5) ----

func TestReloadFromDiskCommand(t *testing.T) {
	h, root := saveRig(t)
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	p := filepath.Join(root, "src", "irq.asm")
	h.s.openPath(p)
	od := h.s.docByPath(p)
	if on, _ := h.s.cmdState(ide.CmdFileReload); !on {
		t.Fatal("disabled on a file tab")
	}
	// clean tab: reloads without a question, even a change the check missed
	must(t, os.WriteFile(p, []byte("rti\n"), 0o644))
	h.s.disp.Do(ide.CmdFileReload)
	if h.s.modal != nil || string(od.doc.Buf.Bytes()) != "rti\n" {
		t.Fatalf("clean reload: %q modal %v", od.doc.Buf.Bytes(), h.s.modal != nil)
	}
	// dirty tab: asks, Cancel keeps the text, Reload drops it into the history
	editDoc(t, od, "; mine\n")
	must(t, os.WriteFile(p, []byte("nop\n"), 0o644))
	h.s.disp.Do(ide.CmdFileReload)
	if h.s.modal == nil {
		t.Fatal("no question for a dirty tab")
	}
	h.s.modal = nil // Cancel
	if !strings.HasPrefix(string(od.doc.Buf.Bytes()), "; mine") {
		t.Fatal("Cancel dropped the text")
	}
	h.s.disp.Do(ide.CmdFileReload)
	answerModal(h, 0)
	h.s.histStore().Wait()
	if string(od.doc.Buf.Bytes()) != "nop\n" || od.doc.Buf.Modified() {
		t.Fatalf("not reloaded: %q", od.doc.Buf.Bytes())
	}
	found := false
	for _, v := range h.s.histStore().Versions(h.s.histKey(p)) {
		found = found || v.Action == localhist.ActionDiscard
	}
	if !found {
		t.Fatal("discarded text not in the history")
	}
	// Untitled: disabled with a reason
	h.s.newUntitled()
	if on, _ := h.s.cmdState(ide.CmdFileReload); on || h.s.cmdDisabledReason(ide.CmdFileReload) == "" {
		t.Fatal("enabled on an Untitled tab")
	}
}

func TestReloadFromDiskHexTab(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "o.bin")
	must(t, os.WriteFile(p, []byte{1, 2, 3, 4}, 0o644))
	bt := openHexTab(t, h, p)
	must(t, bt.doc.Set(0, 9))
	must(t, os.WriteFile(p, []byte{5, 6, 7, 8}, 0o644))
	h.s.disp.Do(ide.CmdFileReload)
	if h.s.modal == nil {
		t.Fatal("no question for a dirty hex tab")
	}
	answerModal(h, 0)
	if !bytes.Equal(bt.doc.Bytes(), []byte{5, 6, 7, 8}) {
		t.Fatalf("tab holds %v", bt.doc.Bytes())
	}
}
