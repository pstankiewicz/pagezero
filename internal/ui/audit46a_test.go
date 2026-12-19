package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/vim"
	"pagezero/internal/gfx"
	"pagezero/internal/localhist"
)

// ---- audit 30 A ----

// ":qa!" ends, leaves one Untitled tab and keeps the dropped text.
func TestVimQaBangTerminatesAndKeepsText(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	g := h.s.fgroup()
	done := make(chan struct{})
	go func() {
		h.s.vimCommand(g, g.cur(), vim.Command{Name: "qall", Bang: true})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal(":qa! did not end")
	}
	if n := h.s.totalTabs(); n != 1 || h.s.fgroup().cur().od.doc.Path != "" {
		t.Fatalf("%d tabs, want one Untitled", n)
	}
	h.s.histStore().Wait()
	vs := h.s.histStore().Versions(h.s.histKey(path))
	if len(vs) == 0 || vs[0].Action != localhist.ActionDiscard {
		t.Fatalf("dropped text not in history: %+v", vs)
	}
}

// A waiting write of a !binary range counts as unsaved work when closing.
func TestCloseRangeTabWithWaitingWriteAsks(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "* = $0801\nspr\n\t!binary \"spr.bin\",64\n",
		"spr.bin":       strings.Repeat("A", 64),
	})
	spr := filepath.Join(root, "spr.bin")
	must(t, os.Chmod(spr, 0o444))
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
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
	h.s.modal = nil // Cancel
	g := h.s.fgroup()
	i := -1
	for j, x := range g.tabs {
		if x.gt == tab {
			i = j
		}
	}
	if i < 0 || !g.tabs[i].modified() {
		t.Fatal("the tab with a waiting write is not modified")
	}
	h.s.closeTab(g, i)
	if h.s.modal == nil || indexOfTab(g, g.tabs[i]) < 0 {
		t.Fatal("closing a tab with a waiting write did not ask")
	}
}

// ":wq!" skips the read-only question and closes.
func TestVimWqBangSkipsReadOnlyQuestion(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	must(t, os.Chmod(path, 0o444))
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	g := h.s.fgroup()
	tab := g.cur()
	h.s.vimCommand(g, tab, vim.Command{Name: "wq", Bang: true})
	if h.s.modal != nil {
		t.Fatal("asked about read-only")
	}
	if b, _ := os.ReadFile(path); string(b) != "; mine\none\n" {
		t.Fatalf("disk %q", b)
	}
	if indexOfTab(g, tab) >= 0 {
		t.Fatal("tab still open")
	}
}

// Reload from Disk and ":e!" speak of a reload the user asked for.
func TestReloadWordingIsUserInitiated(t *testing.T) {
	h, od, _ := extRig(t, "one\n")
	h.s.reloadCmd()
	if !strings.Contains(h.s.status, "from disk") || strings.Contains(h.s.status, "outside") {
		t.Fatalf("status %q", h.s.status)
	}
	h.s.status = ""
	h.s.vimReload(od)
	if !strings.Contains(h.s.status, "from disk") || strings.Contains(h.s.status, "outside") {
		t.Fatalf(":e! status %q", h.s.status)
	}
}

// Every write over a binary file keeps a binary copy first.
func TestWritesOverBinaryFileKeepCopy(t *testing.T) {
	h, od, _ := extRig(t, "one\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	dir := filepath.Dir(od.doc.Path)
	bin := []byte{'x', 0, 1, 2}
	for name, run := range map[string]func(p string){
		"saveas!": func(p string) {
			h.s.vimCommand(h.s.fgroup(), h.s.fgroup().cur(), vim.Command{Name: "saveas", Args: p, Bang: true})
		},
		"w! name": func(p string) {
			h.s.vimCommand(h.s.fgroup(), h.s.fgroup().cur(), vim.Command{Name: "write", Args: p, Bang: true})
		},
		"guarded": func(p string) { must(t, h.s.guardedWriteFile(p, []byte("text\n"), 0o644)) },
	} {
		p := filepath.Join(dir, strings.NewReplacer("!", "", " ", "_").Replace(name)+".bin")
		must(t, os.WriteFile(p, bin, 0o644))
		run(p)
		h.s.histStore().Wait()
		vs := h.s.histStore().Versions(h.s.histKey(p))
		if len(vs) == 0 || !vs[0].Binary {
			t.Fatalf("%s: no binary copy: %+v (status %q)", name, vs, h.s.status)
		}
	}
}

// Undo back to the saved Effects bank leaves it clean.
func TestSFXUndoToSavedBankIsClean(t *testing.T) {
	h, _ := saveRig(t)
	h.s.openMusic(musicTabSFX)
	f := &h.s.mus.sfx
	h.s.sfxTrack(func() { f.bank.Effects[0].Volume = 3; h.s.sfxChanged() })
	if !f.dirty {
		t.Fatal("not dirty after an edit")
	}
	h.s.sfxUndo(false)
	if f.dirty {
		t.Fatal("dirty after Undo to the saved bank")
	}
	h.s.sfxUndo(true)
	if !f.dirty {
		t.Fatal("clean after Redo")
	}
}

// A save of a file with mixed line endings says so in the status.
func TestSaveMixedEOLStatus(t *testing.T) {
	h, od, path := extRig(t, "a\r\nb\nc\r\nd\n")
	if !od.doc.Buf.Mixed() {
		t.Skip("file not read as mixed")
	}
	_, err := od.doc.Buf.Edit(0, 0, []byte("; "), buffer.Other)
	must(t, err)
	h.s.saveDoc(od)
	if !strings.Contains(h.s.status, "unified") {
		t.Fatalf("status %q", h.s.status)
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "\r\n") && strings.Contains(strings.ReplaceAll(string(b), "\r\n", ""), "\n") {
		t.Fatalf("still mixed: %q", b)
	}
}
