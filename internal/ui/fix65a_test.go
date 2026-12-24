package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
	"pagezero/internal/lang"
	"pagezero/internal/localhist"
	"pagezero/internal/search"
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

// Find and Replace in Files see the unsaved text of an open file: a name typed
// and not saved is found where it is in the buffer and replaced there, and a
// name already edited away on screen is not counted.
func TestFindInFilesSearchesUnsavedText(t *testing.T) {
	h := findHarness(t, map[string]string{"main.asm": "\tnop\n\tjmp start\n", "lib/u.asm": "\tjsr start\n"})
	root := h.s.exp.rootPath()
	b := h.s.doc.Buf
	b.Edit(0, b.Len(), []byte("\tnop\n\tnop\n\tjmp begin\nstart\trts\n"), 0) // not saved
	h.s.openFind(true, true)
	h.frame()
	h.frame()
	fb := &h.s.fb
	fb.find.SetText("start")
	fb.rep.SetText("go")
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return fb.ff.run != nil && fb.ff.st.Done })
	var main *search.FileResult
	for i := range fb.ff.files {
		if fb.ff.files[i].Rel == "main.asm" {
			main = &fb.ff.files[i]
		}
	}
	if main == nil || len(main.Hits) != 1 || main.Hits[0].Line != 4 || main.Hits[0].Col != 1 {
		t.Fatalf("main.asm hits %+v", main)
	}
	if got := h.s.filesSummary(); got != "2 matches in 2 files" {
		t.Fatalf("summary %q", got)
	}
	h.s.askReplaceInFiles()
	if h.s.modal == nil {
		t.Fatal("no confirmation")
	}
	h.s.answerModal(0)
	h.waitFor("the replacement", func() bool { return strings.HasPrefix(h.s.status, "Replaced") })
	if got := string(b.Bytes()); got != "\tnop\n\tnop\n\tjmp begin\ngo\trts\n" {
		t.Fatalf("buffer %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "main.asm")); string(got) != "\tnop\n\tjmp start\n" {
		t.Fatalf("the open file was written: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "lib/u.asm")); string(got) != "\tjsr go\n" {
		t.Fatalf("lib/u.asm %q", got)
	}
	h.s.stopFiles()
}

// The results know their open documents from the search: pairing them for a
// replacement looks at no file (the file of the tab may even be gone).
func TestReplaceInFilesPairsOpenDocsWithoutTheDisk(t *testing.T) {
	h := findHarness(t, map[string]string{"lib/u.asm": "\tjsr start\n"})
	root := h.s.exp.rootPath()
	h.s.openFind(true, true)
	h.frame()
	h.frame()
	fb := &h.s.fb
	fb.find.SetText("start")
	fb.rep.SetText("go")
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return fb.ff.run != nil && fb.ff.st.Done })
	docOf := h.s.ffDocs()
	for _, fr := range fb.ff.files {
		if got := docOf(fr); (got != nil) != (fr.Rel == "main.asm") || got != nil && got != h.s.docs[0] {
			t.Fatalf("%s paired with %v", fr.Rel, got)
		}
	}
	must(t, os.Remove(filepath.Join(root, "main.asm")))
	h.s.replaceInFiles()
	h.waitFor("the replacement", func() bool { return strings.HasPrefix(h.s.status, "Replaced") })
	if got := string(h.s.doc.Buf.Bytes()); strings.Contains(got, "start") || !strings.Contains(got, "go") {
		t.Fatalf("buffer %q", got)
	}
	h.s.stopFiles()
}

// Renaming an open file to another extension switches its language at once:
// the highlighter, the editor's language and the providers follow.
func TestRenameOpenFileSwitchesLanguage(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\tnop\n", "notes.txt": "start\tlda #1\n"}, "main.asm")
	root := h.s.ws.Project.Root
	from, to := filepath.Join(root, "notes.txt"), filepath.Join(root, "notes.asm")
	h.s.openFileLine("notes.txt", 1, 0)
	h.frame()
	od := h.s.docs[len(h.s.docs)-1]
	if od.doc.Path != from || od.doc.HL != nil {
		t.Fatalf("opened %q, HL %v", od.doc.Path, od.doc.HL)
	}
	must(t, os.Rename(from, to))
	h.s.renamePath(from, to)
	h.frame()
	if od.doc.Lang.Name != lang.ForPath(to).Name || od.doc.HL == nil || od.ed.HL != od.doc.HL {
		t.Fatalf("language %q, HL %v / %v", od.doc.Lang.Name, od.doc.HL, od.ed.HL)
	}
	// And back: plain text again, no highlighter left behind.
	must(t, os.Rename(to, from))
	h.s.renamePath(to, from)
	h.frame()
	if od.doc.Lang.Name != lang.ForPath(from).Name || od.doc.HL != nil || od.ed.HL != nil {
		t.Fatalf("back: language %q, HL %v / %v", od.doc.Lang.Name, od.doc.HL, od.ed.HL)
	}
}

// A move where some entries fail says so in the toast and the status line,
// not only "Moved N items".
func TestPartialMoveKeepsTheFailure(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\tnop\n", "src/a.asm": "a\n", "src/b.asm": "b\n", "dst/a.asm": "x\n"}, "main.asm")
	h.waitTree()
	root := h.s.ws.Project.Root
	a := &node{path: filepath.Join(root, "src", "a.asm"), name: "a.asm"}
	b := &node{path: filepath.Join(root, "src", "b.asm"), name: "b.asm"}
	dst := &node{path: filepath.Join(root, "dst"), name: "dst", dir: true}
	h.s.expMoveMany([]*node{a, b}, dst)
	if _, err := os.Stat(filepath.Join(root, "dst", "b.asm")); err != nil {
		t.Fatal("b.asm was not moved")
	}
	if !strings.Contains(h.s.status, "Moved 1 item") || !strings.Contains(h.s.status, "1 failed") || !strings.Contains(h.s.status, "a.asm") {
		t.Fatalf("status %q", h.s.status)
	}
	if n := len(h.s.toasts.list); n == 0 || h.s.toasts.list[n-1].text != h.s.status {
		t.Fatalf("toast %+v", h.s.toasts.list)
	}
}

// On a file system that ignores case, a stored path may spell the renamed
// folder with letters whose lower case has another byte length (İ and i):
// the rest of the path is cut by its elements, not by bytes.
func TestRenameMoversCutByElements(t *testing.T) {
	if ide.PathKey("A") == "A" {
		t.Skip("the file system keeps case")
	}
	h := memProject(t, "en", map[string]string{"main.asm": "\tnop\n"}, "main.asm")
	root := h.s.ws.Project.Root
	for _, tc := range [][2]string{{"ix", "\u0130x"}, {"\u0130x", "ix"}} {
		from, to := filepath.Join(root, tc[0]), filepath.Join(root, "new")
		abs, rel := h.s.renameMovers(from, to)
		got, ok := abs(filepath.Join(root, tc[1], "file.asm"))
		if want := filepath.Join(to, "file.asm"); !ok || got != want {
			t.Errorf("%q: abs %q %v, want %q", tc, got, ok, want)
		}
		got, ok = rel(tc[1] + "/sub/file.asm")
		if !ok || got != "new/sub/file.asm" {
			t.Errorf("%q: rel %q %v", tc, got, ok)
		}
	}
}
