package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/vim"
	"pagezero/internal/ide"
	"pagezero/internal/localhist"
)

// ---- a dirty text tab whose file turns binary (audit 29 A, BUG 1) ----

func histBinary(h *harness, path string) (data []byte, ok bool) {
	st := h.s.histStore()
	st.Wait()
	key := h.s.histKey(path)
	for _, v := range st.Versions(key) {
		if v.Binary {
			d, err := st.Content(key, v)
			return d, err == nil
		}
	}
	return nil, false
}

func TestDirtyTabFileTurnsBinaryKeepMineStillAsksAndKeepsCopy(t *testing.T) {
	h, od, path := extRig(t, "one\ntwo\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	editDoc(t, od, "; mine\n")
	bin := []byte{'A', 'B', 0, 0x0D, 0x0A, 'C', 0xFF}
	extOutside(t, path, string(bin))
	extFocus(h)
	tt := h.s.toastByKey("ext:" + path)
	if tt == nil || !strings.Contains(tt.text, "binary") {
		t.Fatalf("toast %+v", tt)
	}
	tt.acts[1].act() // Keep mine
	if !strings.Contains(h.s.status, "binary") {
		t.Fatalf("status %q", h.s.status)
	}
	if h.s.saveDoc(od) || h.s.modal == nil {
		t.Fatalf("saved silently: modal %v", h.s.modal != nil)
	}
	m := h.s.modal
	if !strings.Contains(m.title, "binary") || !strings.Contains(m.msg, "binary file") || !strings.Contains(m.msg, "Save As") {
		t.Fatalf("question %q / %q", m.title, m.msg)
	}
	if !strings.Contains(m.msg, "keeps a copy") {
		t.Fatalf("no promise of a copy: %q", m.msg)
	}
	last := m.btns[len(m.btns)-1]
	if !last.cancel || !last.def {
		t.Fatal("Cancel is not the default")
	}
	var sawAs bool
	for _, b := range m.btns {
		sawAs = sawAs || b.label == "Save As"
		if b.def && !b.cancel {
			t.Fatal("the default is not Cancel")
		}
	}
	if !sawAs {
		t.Fatal("no Save As")
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, bin) {
		t.Fatalf("file written before the answer: %x", got)
	}
	// Cancel changes nothing and a later save asks again
	h.s.modal = nil
	if h.s.saveDoc(od) || h.s.modal == nil {
		t.Fatal("second save did not ask")
	}
	// Overwrite
	for i, b := range h.s.modal.btns {
		if b.label == "Overwrite" {
			answerModal(h, i)
			break
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "; mine\none\ntwo\n" {
		t.Fatalf("file %q", got)
	}
	if d, ok := histBinary(h, path); !ok || !bytes.Equal(d, bin) {
		t.Fatalf("binary bytes not in history: %v %x", ok, d)
	}
}

func TestDirtyTabFileTurnsBinaryWithoutFocusCheckAsksSpecifically(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	editDoc(t, od, "x")
	bin := []byte{0, 1, 2, 3}
	extOutside(t, path, string(bin))
	if h.s.saveDoc(od) || h.s.modal == nil || !strings.Contains(h.s.modal.title, "binary") {
		t.Fatalf("modal %+v", h.s.modal)
	}
	for i, b := range h.s.modal.btns {
		if b.label == "Overwrite" {
			answerModal(h, i)
		}
	}
	if d, ok := histBinary(h, path); !ok || !bytes.Equal(d, bin) {
		t.Fatal("no safety copy")
	}
}

func TestBinarySafetyCopyOffWhenHistoryOff(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	h.s.lh.off = true
	editDoc(t, od, "x")
	extOutside(t, path, "a\x00b")
	h.s.saveDoc(od)
	if h.s.modal == nil || strings.Contains(h.s.modal.msg, "keeps a copy") || !strings.Contains(h.s.modal.msg, "will not be kept") {
		t.Fatalf("message %+v", h.s.modal)
	}
}

func TestHistoryPanelNeverShowsBinaryVersionAsText(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	editDoc(t, od, "x")
	extOutside(t, path, "a\x00b")
	h.s.saveDoc(od)
	for i, b := range h.s.modal.btns {
		if b.label == "Overwrite" {
			answerModal(h, i)
		}
	}
	h.s.histStore().Wait()
	h.s.showLocalHistory()
	h.waitFor("history list", func() bool { h.s.historyFrame(); return h.s.lh.p.loaded })
	p := &h.s.lh.p
	p.sel = -1
	for i, v := range p.vers {
		if v.Binary {
			p.sel = i
		}
	}
	if p.sel < 0 {
		t.Fatal("no binary version listed")
	}
	h.waitFor("content", func() bool { h.s.historyFrame(); return p.haveHash == p.vers[p.sel].Hash })
	if p.diff != nil || h.s.historyReason() == "" || h.s.histNote() == "" {
		t.Fatalf("binary shown as text: diff %v reason %q", p.diff, h.s.historyReason())
	}
	before := string(od.doc.Buf.Bytes())
	h.s.histRestore()
	if string(od.doc.Buf.Bytes()) != before {
		t.Fatal("restored binary into the text tab")
	}
}

// ---- :e! keeps the discarded text (PROBLEM 1) and speaks on Untitled (PROBLEM 3) ----

func TestVimReloadKeepsDiscardedEdits(t *testing.T) {
	for _, nul := range []bool{false, true} {
		h, od, path := extRig(t, "one\n")
		h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
		editDoc(t, od, "; mine\n")
		disk := "two\n"
		if nul {
			disk = "a\x00b"
		}
		must(t, os.WriteFile(path, []byte(disk), 0o644))
		g := h.s.fgroup()
		h.s.vimCommand(g, g.cur(), vim.Command{Name: "edit", Bang: true})
		h.s.histStore().Wait()
		found := false
		st, key := h.s.histStore(), h.s.histKey(path)
		for _, v := range st.Versions(key) {
			if d, err := st.Content(key, v); v.Action == localhist.ActionDiscard && err == nil && string(d) == "; mine\none\n" {
				found = true
			}
		}
		if !found {
			t.Fatalf("nul=%v: the discarded text is not in the history", nul)
		}
		if !nul && !strings.Contains(h.s.status, "local history") {
			t.Fatalf("status %q", h.s.status)
		}
	}
}

func TestVimReloadOnUntitledSaysWhy(t *testing.T) {
	h, _, _ := extRig(t, "one\n")
	h.s.newUntitled()
	h.s.status = ""
	g := h.s.fgroup()
	h.s.vimCommand(g, g.cur(), vim.Command{Name: "edit", Bang: true})
	if h.s.status != h.s.tr.T("why_reload_none") || h.s.status == "" {
		t.Fatalf("status %q", h.s.status)
	}
}

// ---- a graphics tab that cannot reload (PROBLEM 2) ----

func TestGfxTabCannotReloadSaysSo(t *testing.T) {
	h, dir := binRig(t)
	p := filepath.Join(dir, "c.64c")
	writeCharset(t, p)
	gt := openGfxTab(t, h, p)
	old := gt.ed
	extOutside(t, p, "garbage not a charset")
	extFocus(h)
	if gt.ed != old {
		t.Fatal("the tab was replaced")
	}
	st := h.s.status
	if strings.Contains(st, "Cannot open") || !strings.Contains(st, "still shows the previous picture") ||
		!strings.Contains(st, "c.64c") {
		t.Fatalf("status %q", st)
	}
	if tt := h.s.toastByKey("ext:" + p); tt == nil || len(tt.acts) != 1 {
		t.Fatalf("toast %+v", tt)
	}
}

// ---- :w onto the tab's own file by another spelling (PROPOSAL 1) ----

func TestVimWriteToOwnFileUnderALinkIsAPlainWrite(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	link := filepath.Join(filepath.Dir(path), "inc.lnk")
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	editDoc(t, od, "; mine\n")
	g := h.s.fgroup()
	h.s.vimCommand(g, g.cur(), vim.Command{Name: "write", Args: link})
	if got, _ := os.ReadFile(path); string(got) != "; mine\none\n" || od.doc.Buf.Modified() {
		t.Fatalf("file %q status %q", got, h.s.status)
	}
	editDoc(t, od, "; more\n")
	h.s.vimCommand(g, g.cur(), vim.Command{Name: "write", Args: link, Bang: true})
	if got, _ := os.ReadFile(path); string(got) != "; more\n; mine\none\n" {
		t.Fatalf("file %q status %q", got, h.s.status)
	}
	if od.doc.Path != path {
		t.Fatalf("the tab moved to %q", od.doc.Path)
	}
}

// ---- B30-P2: a binary version can be saved and restored ----

// binHistRig makes a text file that turns binary outside, is overwritten, and
// leaves the old bytes as a binary safety copy; the panel shows that version.
func binHistRig(t *testing.T, bin string) (*harness, *openDoc, string) {
	t.Helper()
	h, od, path := extRig(t, "one\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	editDoc(t, od, "x")
	extOutside(t, path, bin)
	h.s.saveDoc(od)
	for i, b := range h.s.modal.btns {
		if b.label == "Overwrite" {
			answerModal(h, i)
		}
	}
	h.s.histStore().Wait()
	h.s.showLocalHistory()
	h.waitFor("history list", func() bool { h.s.historyFrame(); return h.s.lh.p.loaded })
	p := &h.s.lh.p
	p.sel = -1
	for i, v := range p.vers {
		if v.Binary {
			p.sel = i
		}
	}
	if p.sel < 0 {
		t.Fatal("no binary version listed")
	}
	return h, od, path
}

func TestHistorySaveBinaryVersionAs(t *testing.T) {
	bin := "a\x00b\xff\xfe\r\n\x01"
	h, od, path := binHistRig(t, bin)
	if why := h.s.historyReasonFor(ide.CmdLocalHistorySaveAs); why != "" {
		t.Fatalf("Save As is off: %s", why)
	}
	if h.s.historyReasonFor(ide.CmdLocalHistoryCompare) == "" || h.s.historyReasonFor(ide.CmdLocalHistoryCopy) == "" {
		t.Fatal("Compare and Copy must stay off for a binary version")
	}
	out := filepath.Join(t.TempDir(), "copy.bin")
	h.s.dlg.saveFile = func(string) (string, error) { return out, nil }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	h.s.runCommand(ide.CmdLocalHistorySaveAs)
	h.waitFor("saved", func() bool {
		h.frame()
		h.s.pollPack()
		d, err := os.ReadFile(out)
		return err == nil && string(d) == bin
	})
	// Never over the file of the panel.
	h.s.dlg.saveFile = func(string) (string, error) { return path, nil }
	before, _ := os.ReadFile(path)
	h.s.runCommand(ide.CmdLocalHistorySaveAs)
	h.waitFor("refused", func() bool { h.frame(); return strings.Contains(h.s.status, "Use Restore") })
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatal("Save As wrote over the file")
	}
	_ = od
}

func TestHistoryRestoreBinaryVersion(t *testing.T) {
	bin := "a\x00b\xff\xfe"
	h, od, path := binHistRig(t, bin)
	now := "now text\n"
	must(t, os.WriteFile(path, []byte(now), 0o644))
	h.s.reloadFromDisk(od)
	h.s.runCommand(ide.CmdLocalHistoryRestore)
	h.frame()
	if h.s.modal == nil {
		t.Fatalf("no question: %q", h.s.status)
	}
	if d, _ := os.ReadFile(path); string(d) != now {
		t.Fatal("the file changed before the answer")
	}
	for i, b := range h.s.modal.btns {
		if b.label == "Restore" {
			answerModal(h, i)
		}
	}
	h.waitFor("restored", func() bool { h.frame(); h.s.pollPack(); d, _ := os.ReadFile(path); return string(d) == bin })
	h.s.histStore().Wait()
	st, key := h.s.histStore(), h.s.histKey(path)
	found := false
	for _, v := range st.Versions(key) {
		if d, err := st.Content(key, v); err == nil && string(d) == now {
			found = true
		}
	}
	if !found {
		t.Fatal("the file before the restore was not kept")
	}
	if strings.Contains(string(od.doc.Buf.Bytes()), "now text") {
		t.Fatal("the open tab was not reloaded")
	}
}
