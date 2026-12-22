package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/ide"
	"pagezero/internal/localhist"
	"pagezero/internal/settings"
)

func lhProject(t *testing.T, lang string) *harness {
	h := memProject(t, lang, map[string]string{"main.asm": "\t* = $0801\nlda #1\nrts\n"}, "main.asm")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	return h
}

// saveAs types a new text into the shown file and saves it.
func (h *harness) lhSave(text string) {
	h.t.Helper()
	b := h.s.doc.Buf
	if _, err := b.Edit(0, b.Len(), []byte(text), 0); err != nil {
		h.t.Fatal(err)
	}
	h.s.runCommand(ide.CmdFileSave)
	h.s.histStore().Wait()
}

func TestLocalHistorySaveKeepsPreviousText(t *testing.T) {
	h := lhProject(t, "en")
	first := string(h.s.doc.Buf.Bytes())
	h.lhSave("one\n")
	h.lhSave("two\n")
	st := h.s.histStore()
	key := h.s.histKey(h.s.doc.Path)
	vs := st.Versions(key)
	if len(vs) != 2 || vs[0].Action != localhist.ActionSave {
		t.Fatalf("%+v", vs)
	}
	if c, _ := st.Content(key, vs[1]); string(c) != first {
		t.Fatalf("oldest %q", c)
	}
	if c, _ := st.Content(key, vs[0]); string(c) != "one\n" {
		t.Fatalf("newest %q", c)
	}
	// Nothing is written into the project.
	ents, _ := os.ReadDir(filepath.Dir(h.s.doc.Path))
	for _, e := range ents {
		if strings.Contains(e.Name(), "histor") {
			t.Fatalf("project has %s", e.Name())
		}
	}
}

func TestLocalHistoryOffKeepsNothing(t *testing.T) {
	h := lhProject(t, "en")
	h.s.histConfigure(settings.History{Enabled: false})
	h.lhSave("one\n")
	if n := len(h.s.histStore().Versions(h.s.histKey(h.s.doc.Path))); n != 0 {
		t.Fatalf("%d versions", n)
	}
	h.s.runCommand(ide.CmdFileLocalHistory)
	var seen []string
	textSpy = func(s string) { seen = append(seen, s) }
	h.frame()
	textSpy = nil
	if !strings.Contains(strings.Join(seen, "|"), "Local history is off") {
		t.Fatalf("%q", seen)
	}
}

func TestLocalHistoryRestoreIsOneUndoableEdit(t *testing.T) {
	h := lhProject(t, "en")
	orig := string(h.s.doc.Buf.Bytes())
	h.lhSave("one\n")
	h.lhSave("two\n")
	h.s.runCommand(ide.CmdFileLocalHistory)
	h.waitFor("versions", func() bool { h.frame(); return h.s.lh.p.loaded && len(h.s.lh.p.vers) == 2 })
	h.press(key.NameDownArrow, 0) // the oldest
	h.waitFor("content", func() bool { h.frame(); return h.s.historyReason() == "" })
	if len(h.s.lh.p.diff) == 0 {
		t.Fatal("no diff")
	}
	disk, _ := os.ReadFile(h.s.doc.Path)
	h.s.runCommand(ide.CmdLocalHistoryRestore)
	h.frame()
	if got := string(h.s.doc.Buf.Bytes()); got != orig {
		t.Fatalf("restored %q want %q", got, orig)
	}
	after, _ := os.ReadFile(h.s.doc.Path)
	if string(after) != string(disk) {
		t.Fatal("restore wrote the disk")
	}
	if !h.s.doc.Buf.Modified() {
		t.Fatal("restore left the buffer clean")
	}
	if len(h.s.toasts.list) == 0 {
		t.Fatal("no toast")
	}
	h.s.doc.Buf.Undo()
	if got := string(h.s.doc.Buf.Bytes()); got != "two\n" {
		t.Fatalf("one undo gave %q", got)
	}
	// The text it replaced is kept as a Restore version.
	h.s.histStore().Wait()
	vs := h.s.histStore().Versions(h.s.histKey(h.s.doc.Path))
	if len(vs) != 3 || vs[0].Action != localhist.ActionRestore {
		t.Fatalf("%+v", vs)
	}
}

func TestLocalHistoryCompareOpensDiffTab(t *testing.T) {
	h := lhProject(t, "en")
	h.lhSave("one\n")
	h.s.runCommand(ide.CmdFileLocalHistory)
	h.waitFor("content", func() bool { h.frame(); return h.s.historyReason() == "" })
	n := len(h.s.docs)
	h.s.runCommand(ide.CmdLocalHistoryCompare)
	h.frame()
	if len(h.s.docs) != n+1 {
		t.Fatal("no diff tab")
	}
	if txt := string(h.s.cur.doc.Buf.Bytes()); !strings.Contains(txt, "-lda #1") || !strings.Contains(txt, "+one") {
		t.Fatalf("%q", txt)
	}
}

func TestLocalHistoryDisabledReasons(t *testing.T) {
	h := lhProject(t, "en")
	if on, _ := h.s.cmdState(ide.CmdLocalHistoryRestore); on {
		t.Fatal("restore enabled with no panel")
	}
	if why := h.s.specificReason(ide.CmdLocalHistoryRestore); !strings.Contains(why, "Local History") {
		t.Fatalf("%q", why)
	}
	if on, _ := h.s.cmdState(ide.CmdFileLocalHistory); !on {
		t.Fatal("history of a saved file disabled")
	}
	h.s.newUntitled()
	h.frame()
	if on, _ := h.s.cmdState(ide.CmdFileLocalHistory); on {
		t.Fatal("history of an untitled file enabled")
	}
	if why := h.s.specificReason(ide.CmdFileLocalHistory); !strings.Contains(why, "save the file") {
		t.Fatalf("%q", why)
	}
}

func TestLocalHistoryPanelBothLocalesAndSizes(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := lhProject(t, lang)
		h.s.runCommand(ide.CmdFileLocalHistory)
		var seen []string
		textSpy = func(s string) { seen = append(seen, s) }
		h.waitFor("empty", func() bool { h.frame(); return h.s.lh.p.loaded })
		h.frame()
		textSpy = nil
		want := "No versions yet"
		if lang == "pl" {
			want = "Brak wersji"
		}
		if !strings.Contains(strings.Join(seen, "|"), want) {
			t.Fatalf("%s: empty state %q", lang, seen)
		}
		h.lhSave("one\n")
		h.s.runCommand(ide.CmdFileLocalHistory)
		h.waitFor("diff", func() bool { h.frame(); return len(h.s.lh.p.diff) > 0 })
		for _, size := range []image.Point{{600, 400}, {1100, 640}, {3000, 1500}} {
			h.size = size
			h.frame()
			var cut []string
			textClipSpy = func(x string) { cut = append(cut, x) }
			h.frame()
			textClipSpy = nil
			what := fmt.Sprintf("%s %v", lang, size)
			for _, c := range cut {
				t.Errorf("%s: text does not fit its width: %q", what, c)
			}
			if n := h.checkClickable(what); n == 0 {
				t.Errorf("%s: no clickable node: the panel is not drawn", what)
			}
			// The panel and everything in it stays inside the window.
			win := image.Rectangle{Max: size}
			for _, n := range h.semNodes() {
				if b := n.Desc.Bounds; !b.Empty() && b.Dx() < 1<<16 && !b.In(win) { // the root has no bounds
					t.Errorf("%s: node %q %v leaves the window", what, n.Desc.Label, b)
				}
			}
		}
		h.press(key.NameEscape, 0)
		h.frame()
		if h.s.lh.p.visible {
			t.Fatalf("%s: Escape left the panel", lang)
		}
		for _, c := range []ide.Command{ide.CmdFileLocalHistory, ide.CmdLocalHistoryRestore, ide.CmdLocalHistoryCompare, ide.CmdLocalHistoryCopy, ide.CmdFileClearLocalHistory} {
			if s := h.s.cmdTitle(c); s == "" || strings.HasPrefix(s, "cmd_") {
				t.Errorf("%s title %q", c, s)
			}
		}
	}
}

func TestLocalHistoryTabMenuHasEntry(t *testing.T) {
	h := lhProject(t, "pl")
	g := h.s.fgroup()
	found := false
	for _, it := range h.s.tabMenuItems(g, 0) {
		if it.cmd == ide.CmdFileLocalHistory {
			found = true
		}
	}
	if !found || h.s.cmdTitle(ide.CmdFileLocalHistory) != "Historia lokalna…" {
		t.Fatal(found, h.s.cmdTitle(ide.CmdFileLocalHistory))
	}
}

func TestLocalHistoryClearAsksWithSize(t *testing.T) {
	h := lhProject(t, "en")
	h.lhSave("one\n")
	h.s.runCommand(ide.CmdFileClearLocalHistory)
	h.waitFor("question", func() bool { h.frame(); return h.s.modal != nil && h.s.modal.title != "" })
	if !strings.Contains(h.s.modal.msg, " B") || !strings.Contains(h.s.modal.msg, "1 file") {
		t.Fatalf("%q", h.s.modal.msg)
	}
	h.s.modal.btns[0].act()
	h.waitFor("cleared", func() bool { h.frame(); n, _ := h.s.histStore().Size(); return n == 0 })
}

func TestLocalHistoryKeysWindowsPathsAndCRLF(t *testing.T) {
	h := lhProject(t, "en")
	h.s.histKeep(filepath.Join(h.s.exp.rootPath(), "crlf.asm"), []byte("a\r\nb\r\n"), localhist.ActionReplace)
	h.s.histStore().Wait()
	vs := h.s.histStore().Versions(h.s.histKey(filepath.Join(h.s.exp.rootPath(), "crlf.asm")))
	if len(vs) != 1 || vs[0].Action != localhist.ActionReplace {
		t.Fatal(vs)
	}
	if runtime.GOOS == "windows" && h.s.histKey(`C:\x\a.asm`) != h.s.histKey(`c:/x/a.asm`) {
		t.Fatal("key differs by case")
	}
}

// Many saves leave the folder and the queue bounded (memory does not grow).
func TestLocalHistoryRepeatedSavesBounded(t *testing.T) {
	h := lhProject(t, "en")
	h.s.histConfigure(settings.History{Enabled: true, MaxVersions: 5})
	for i := 0; i < 40; i++ {
		h.lhSave(strings.Repeat("x", 50) + string(rune('a'+i%26)) + string(rune('A'+i/26)) + "\n")
	}
	if n := len(h.s.histStore().Versions(h.s.histKey(h.s.doc.Path))); n != 5 {
		t.Fatalf("%d versions", n)
	}
}

func TestLocalHistoryBulkEditsKeepBeforeText(t *testing.T) {
	h := lhProject(t, "en")
	root := h.s.exp.rootPath()
	for kind, want := range map[string]localhist.Action{"all": localhist.ActionReplace, "rename": localhist.ActionRename} {
		rel := kind + ".asm"
		u := h.s.beginBulk(kind, root, false)
		u.addFile(rel, []byte("before "+kind+"\n"), [32]byte{})
		h.s.histStore().Wait()
		abs := filepath.Join(root, rel)
		vs := h.s.histStore().Versions(h.s.histKey(abs))
		if len(vs) != 1 || vs[0].Action != want {
			t.Fatalf("%s: %+v", kind, vs)
		}
	}
}

func TestLocalHistorySaveReadsNothingAndTracksDisk(t *testing.T) {
	h := lhProject(t, "en")
	od := h.s.doc
	if len(h.s.cur.hDisk) == 0 || h.s.cur.hSize == 0 {
		t.Fatal("the opened text is not tracked")
	}
	h.lhSave("one\n")
	if string(h.s.cur.hDisk) != "one\n" {
		t.Fatalf("not tracked after save: %q", h.s.cur.hDisk)
	}
	_ = od
	// Closing the document releases the text.
	cur := h.s.cur
	cur.free()
	if cur.hDisk != nil {
		t.Fatal("text kept after close")
	}
}

func TestLocalHistoryChangedBehindBackKeepsBoth(t *testing.T) {
	h := lhProject(t, "en")
	known := string(h.s.cur.hDisk)
	if err := os.WriteFile(h.s.doc.Path, []byte("outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Make sure the stat differs even on a coarse clock.
	h.s.cur.hSize++
	h.lhSave("mine\n")
	// The save asks before it replaces a file that changed outside.
	if h.s.modal == nil {
		t.Fatal("no question")
	}
	h.s.modal.btns[1].act() // Overwrite
	h.s.modal = nil
	time.Sleep(50 * time.Millisecond)
	h.s.histStore().Wait()
	vs := h.s.histStore().Versions(h.s.histKey(h.s.doc.Path))
	got := map[string]bool{}
	for _, v := range vs {
		c, _ := h.s.histStore().Content(h.s.histKey(h.s.doc.Path), v)
		got[string(c)] = true
	}
	if len(vs) != 2 || !got[known] || !got["outside\n"] {
		t.Fatalf("%d versions %v", len(vs), got)
	}
}

// histFlush ends the background read and the queued write, so a save right
// before quit is on disk when the window closes.
func TestHistFlushWaitsForReadsAndWrites(t *testing.T) {
	h := lhProject(t, "")
	s := h.s
	abs := filepath.Join(s.exp.rootPath(), "main.asm")
	if err := os.WriteFile(abs, []byte("lda #7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.histKeepFileBG(abs, localhist.ActionSave)
	s.histFlush(5 * time.Second)
	if n := len(s.lh.store.Versions(s.histKey(abs))); n == 0 {
		t.Fatal("no version on disk after histFlush")
	}
}
