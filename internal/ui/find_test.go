package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"

	"pagezero/internal/ide"
)

const findSrc = "start\tlda #1\n\tsta $d020\n\tjmp start\n\tlda #2\n\tjsr start\n"

func findHarness(t *testing.T, files map[string]string) *harness {
	t.Helper()
	if files == nil {
		files = map[string]string{}
	}
	if _, ok := files["main.asm"]; !ok {
		files["main.asm"] = findSrc
	}
	return memProject(t, "en", files, "main.asm")
}

// pressCmd presses the first key bound to a command.
func (h *harness) pressCmd(c ide.Command) {
	h.t.Helper()
	bs := h.s.keymap.Keys(c)
	if len(bs) == 0 {
		h.t.Fatalf("no key for %s", c)
	}
	h.press(bs[0].Name, bs[0].Modifiers)
}

func TestFindBarSeedsStepsAndCounts(t *testing.T) {
	h := findHarness(t, nil)
	h.s.ed.SetCaret(1) // inside "start"
	h.pressCmd(ide.CmdEditFind)
	b := &h.s.fb
	if !b.open || b.find.Text() != "start" {
		t.Fatalf("open=%v text=%q: not seeded from the word at the caret", b.open, b.find.Text())
	}
	h.waitFor("the count", func() bool { return h.s.countText() != "" && h.s.countText() != "…" })
	if got := h.s.countText(); got != "1 of 3" {
		t.Fatalf("count %q", got)
	}
	if lo, hi := h.s.ed.Selection(); lo != 0 || hi != 5 {
		t.Fatalf("the first match is not selected: %d-%d", lo, hi)
	}
	h.press(key.NameReturn, 0)
	h.waitFor("2 of 3", func() bool { return h.s.countText() == "2 of 3" })
	h.press(key.NameReturn, key.ModShift)
	h.waitFor("1 of 3 again", func() bool { return h.s.countText() == "1 of 3" })
	h.pressCmd(ide.CmdEditFindNext)
	h.pressCmd(ide.CmdEditFindNext)
	h.pressCmd(ide.CmdEditFindNext) // wraps
	if h.s.fb.note != "Search wrapped" {
		t.Fatalf("note %q", h.s.fb.note)
	}
	// Options: whole word and case.
	h.s.toggleOpt(0)
	b.find.SetText("START")
	h.frame()
	h.frame()
	if b.m == nil {
		t.Fatal("no matcher")
	}
	h.waitFor("no results with case", func() bool { return h.s.countText() == "No results" })
	// A bad pattern is reported, not crashed on.
	h.s.toggleOpt(2)
	b.find.SetText("(")
	h.frame()
	h.frame()
	if b.errMsg == "" || b.m != nil {
		t.Fatalf("bad regex: err %q", b.errMsg)
	}
	// Escape closes the bar and clears the highlight.
	h.press(key.NameEscape, 0)
	if b.open || h.s.ed.Finding() != nil {
		t.Fatal("Escape did not close the find bar")
	}
}

func TestFindBarHighlightsAndSelectsAll(t *testing.T) {
	h := findHarness(t, nil)
	h.pressCmd(ide.CmdEditFind)
	h.s.fb.find.SetText("lda")
	h.frame()
	h.frame()
	if h.s.ed.Finding() == nil {
		t.Fatal("the editor does not highlight the pattern")
	}
	h.s.runCommand(ide.CmdEditFindSelectAll)
	if h.s.ed.CaretCount() != 2 {
		t.Fatalf("%d carets, want 2", h.s.ed.CaretCount())
	}
	h.typeText("ldx")
	if got := string(h.s.doc.Buf.Bytes()); !strings.Contains(got, "ldx #1") || !strings.Contains(got, "ldx #2") {
		t.Fatalf("text %q", got)
	}
}

func TestReplaceInTheBar(t *testing.T) {
	h := findHarness(t, nil)
	h.pressCmd(ide.CmdEditReplace)
	b := &h.s.fb
	if !b.repl {
		t.Fatal("no replace row")
	}
	b.opts.Regex = true
	b.find.SetText(`(l|s)(?:d|t)a (\S+)`)
	b.rep.SetText("$1x $2")
	h.frame()
	h.frame()
	if b.tpl == nil {
		t.Fatalf("no template: %q", b.errMsg)
	}
	h.s.findReplaceAll()
	want := "start\tlx #1\n\tsx $d020\n\tjmp start\n\tlx #2\n\tjsr start\n"
	if got := string(h.s.doc.Buf.Bytes()); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	h.press("Z", key.ModShortcut) // one undo for all of them
	h.s.focus = true
	h.frame()
	h.press("Z", key.ModShortcut)
	if got := string(h.s.doc.Buf.Bytes()); got != findSrc {
		t.Fatalf("after undo %q", got)
	}
}

func TestFindInSelection(t *testing.T) {
	h := findHarness(t, nil)
	// Select the first two lines.
	h.s.ed.SetCaret(0)
	buf := h.s.doc.Buf
	end := buf.LineEnd(1)
	h.s.ed.SetCarets([]buffer.Sel{{Anchor: 0, Head: end}})
	h.pressCmd(ide.CmdEditFind)
	if !h.s.fb.inSel {
		t.Fatal("a multi-line selection is not taken as the scope")
	}
	h.s.fb.find.SetText("lda")
	h.frame()
	h.waitFor("count", func() bool { return h.s.countText() == "1 of 1" })
}

func TestFindCommandsAreInMenusAndPalette(t *testing.T) {
	h := findHarness(t, nil)
	for _, c := range []ide.Command{ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindNext, ide.CmdEditFindPrev,
		ide.CmdEditFindInFiles, ide.CmdEditReplaceInFiles, ide.CmdEditFindSelectAll} {
		if h.s.cmdTitle(c) == string(c) {
			t.Errorf("%s has no title", c)
		}
		if !h.s.cmdEnabled(c) {
			t.Errorf("%s is not enabled with a file and a project open", c)
		}
	}
	// The same through the palette: the menu items exist.
	found := map[ide.Command]bool{}
	for _, top := range h.s.menu.tops {
		for _, it := range top.items() {
			found[it.cmd] = true
		}
	}
	for _, c := range []ide.Command{ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindInFiles} {
		if !found[c] {
			t.Errorf("%s is in no menu", c)
		}
	}
}

func TestPolishFindStrings(t *testing.T) {
	h := memProject(t, "pl", map[string]string{"main.asm": findSrc}, "main.asm")
	h.pressCmd(ide.CmdEditFind)
	h.s.fb.find.SetText("start")
	h.frame()
	h.waitFor("count", func() bool { return strings.Contains(h.s.countText(), " z ") })
}

// ---- find in files ----

func TestFindInFilesPanel(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.asm"), []byte("start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := findHarness(t, map[string]string{
		"irq.asm":      "start2\tinc $d020\n\tjmp start\n",
		"lib/util.asm": "util\tjmp start\n",
		"data.bin":     "start\x00",
	})
	_ = os.Symlink(outside, filepath.Join(h.s.exp.rootPath(), "escape"))
	h.s.ed.SetCaret(1)
	h.pressCmd(ide.CmdEditFindInFiles)
	b := &h.s.fb
	if !b.open || !b.files || b.find.Text() != "start" {
		t.Fatalf("open=%v files=%v text=%q", b.open, b.files, b.find.Text())
	}
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done })
	var names []string
	for _, f := range b.ff.files {
		names = append(names, f.Rel)
		if strings.Contains(f.Rel, "escape") || strings.Contains(f.Rel, "secret") {
			t.Errorf("found %s through a link", f.Rel)
		}
	}
	if got := strings.Join(names, " "); got != "irq.asm lib/util.asm main.asm" {
		t.Fatalf("files %q", got)
	}
	if got := h.s.filesSummary(); got != "6 matches in 3 files" {
		t.Fatalf("summary %q", got)
	}
	// Enter on a match opens the file at it.
	h.s.ed.SetCaret(0)
	b.ff.sel = 1
	for b.ff.rows[b.ff.sel].hit < 0 {
		b.ff.sel++
	}
	row := b.ff.rows[b.ff.sel]
	h.s.jumpToHit(row)
	h.frame()
	want := b.ff.files[row.file]
	if !strings.HasSuffix(filepath.ToSlash(h.s.doc.Path), want.Rel) {
		t.Fatalf("opened %q, want %q", h.s.doc.Path, want.Rel)
	}
	if lo, hi := h.s.ed.Selection(); hi-lo != 5 {
		t.Fatalf("selection %d-%d", lo, hi)
	}
}

func TestReplaceInFilesWithConfirmation(t *testing.T) {
	h := findHarness(t, map[string]string{
		"irq.asm":      "lda start\r\nsta start\r\n",
		"lib/util.asm": "jmp start\n",
	})
	root := h.s.exp.rootPath()
	h.s.openFind(true, true)
	h.frame()
	h.frame()
	b := &h.s.fb
	b.find.SetText("start")
	b.rep.SetText("begin")
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done })
	h.s.askReplaceInFiles()
	if h.s.modal == nil {
		t.Fatal("no confirmation was asked")
	}
	// Nothing is written before the answer.
	if got, _ := os.ReadFile(filepath.Join(root, "lib/util.asm")); string(got) != "jmp start\n" {
		t.Fatalf("changed before confirmation: %q", got)
	}
	h.s.answerModal(0)
	h.waitFor("the replacement", func() bool { return strings.HasPrefix(h.s.status, "Replaced") })
	if got, _ := os.ReadFile(filepath.Join(root, "irq.asm")); string(got) != "lda begin\r\nsta begin\r\n" {
		t.Errorf("irq.asm %q: CRLF lost", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "lib/util.asm")); string(got) != "jmp begin\n" {
		t.Errorf("util.asm %q", got)
	}
	// The open file changed in the editor, not on disk, and can be undone.
	if got := string(h.s.doc.Buf.Bytes()); !strings.Contains(got, "begin") || strings.Contains(got, "start") {
		t.Errorf("main.asm in the editor: %q", got)
	}
	if on, _ := os.ReadFile(filepath.Join(root, "main.asm")); string(on) != findSrc {
		t.Errorf("an open file was written to disk: %q", on)
	}
	h.s.stopFiles()
}
