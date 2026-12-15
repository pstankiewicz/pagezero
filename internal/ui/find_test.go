package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"

	"pagezero/internal/ide"
	"pagezero/internal/search"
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
	if h.s.modal.sel != 0 {
		t.Fatalf("Replace is not the default button: sel %d", h.s.modal.sel)
	}
	h.frame()
	h.press(key.NameReturn, 0) // Enter replaces here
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

// ---- keys from inside the bar, popups, the filter, preserve case ----

func TestFindKeysWorkFromTheBarAndTheResults(t *testing.T) {
	h := findHarness(t, map[string]string{"irq.asm": "jmp start\n"})
	h.s.ed.SetCaret(1)
	h.pressCmd(ide.CmdEditFind)
	b := &h.s.fb
	// Focus is in the find field: F3 still steps.
	h.pressCmd(ide.CmdEditFindNext)
	h.waitFor("2 of 3", func() bool { return h.s.countText() == "2 of 3" })
	h.pressCmd(ide.CmdEditFindPrev)
	h.waitFor("1 of 3", func() bool { return h.s.countText() == "1 of 3" })
	// Find in files from the find field, then keys from the results list.
	h.pressCmd(ide.CmdEditFindInFiles)
	if !b.files {
		t.Fatal("Find in Files from the find field did not switch modes")
	}
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done })
	h.press(key.NameDownArrow, 0) // the field hands the keyboard to the list
	row := b.ff.sel
	h.pressCmd(ide.CmdEditFindNext)
	if b.ff.sel == row {
		t.Fatal("F3 did not step in the results")
	}
	h.pressCmd(ide.CmdEditFind) // back to the file mode, field focused
	if b.files || !b.open {
		t.Fatalf("Find from the results: files=%v open=%v", b.files, b.open)
	}
}

func TestFindClosesPopupsFirst(t *testing.T) {
	h := findHarness(t, nil)
	h.s.openPalette(palCommands)
	h.frame()
	if !h.s.pal.open {
		t.Fatal("the palette did not open")
	}
	h.pressCmd(ide.CmdEditFind)
	if h.s.pal.open || !h.s.fb.open {
		t.Fatalf("palette open=%v, bar open=%v", h.s.pal.open, h.s.fb.open)
	}
	h.press(key.NameEscape, 0)
	// A menu.
	h.s.openTopMenu(1, false)
	h.frame()
	if !h.s.menu.active() {
		t.Fatal("the menu did not open")
	}
	h.pressCmd(ide.CmdEditFind)
	if h.s.menu.active() {
		t.Fatal("the menu stayed open")
	}
	// The hover and F3 with the palette open.
	h.s.ed.ShowHoverText("tip", 0, 3)
	h.s.openPalette(palCommands)
	h.frame()
	h.pressCmd(ide.CmdEditFindNext)
	if h.s.pal.open || h.s.ed.HoverShown() {
		t.Fatalf("palette %v hover %v after F3", h.s.pal.open, h.s.ed.HoverShown())
	}
}

func TestFindInFilesFilter(t *testing.T) {
	h := findHarness(t, map[string]string{
		"irq.inc":     "jmp start\n",
		"build/b.asm": "jmp start\n",
		"lib/u.asm":   "jmp start\n",
	})
	h.s.openFind(false, true)
	h.frame()
	h.frame()
	b := &h.s.fb
	b.find.SetText("start")
	run := func(filter string) string {
		b.glob.SetText(filter)
		h.s.startFiles()
		h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done })
		var out []string
		for _, f := range b.ff.files {
			out = append(out, f.Rel)
		}
		return strings.Join(out, " ")
	}
	if got := run("*.inc"); got != "irq.inc" {
		t.Errorf("include: %q", got)
	}
	if got := run("*.asm, !build/**"); got != "lib/u.asm main.asm" {
		t.Errorf("exclude: %q", got)
	}
	if got := run(`!lib\**`); got != "irq.inc main.asm" {
		t.Errorf("windows separators: %q", got)
	}
	b.glob.SetText(strings.Repeat("a,", 300))
	h.s.startFiles()
	if !b.globBad || b.errMsg == "" {
		t.Error("a bad filter was not reported")
	}
	h.s.stopFiles()
}

func TestPreserveCaseInTheBar(t *testing.T) {
	h := findHarness(t, map[string]string{"main.asm": "Start START start\n"})
	h.s.openFind(true, false)
	h.frame()
	h.frame()
	b := &h.s.fb
	b.find.SetText("start")
	b.rep.SetText("begin")
	h.s.togglePreserve()
	h.s.findReplaceAll()
	if got := string(h.s.doc.Buf.Bytes()); got != "Begin BEGIN begin\n" {
		t.Fatalf("got %q", got)
	}
	h.s.runCommand(ide.CmdEditFindPreserveCase)
	if b.preserve {
		t.Fatal("the command did not toggle the option")
	}
}

func TestRegexWholeWordWithPolishLetters(t *testing.T) {
	h := findHarness(t, map[string]string{"main.asm": "żółć żółćx łżółć\n"})
	h.s.openFind(false, false)
	h.frame()
	h.frame()
	b := &h.s.fb
	b.opts.Regex, b.opts.Word = true, true
	b.find.SetText(`ż\p{L}+ć`)
	h.s.findChanged()
	h.waitFor("the count", func() bool { return h.s.countText() == "1 of 1" })
}

func TestReplaceInFilesNeedsNoSearchAfterTheReplacementChanges(t *testing.T) {
	h := findHarness(t, map[string]string{"irq.asm": "jmp start\n"})
	h.s.openFind(true, true)
	h.frame()
	h.frame()
	b := &h.s.fb
	b.find.SetText("start")
	b.rep.SetText("begin")
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done })
	// A new replacement: Replace All still asks at once, without a search.
	b.rep.SetText("go")
	h.s.findChanged()
	h.s.status = ""
	h.s.askReplaceInFiles()
	if h.s.modal == nil || h.s.status != "" {
		t.Fatalf("modal %v status %q", h.s.modal != nil, h.s.status)
	}
	h.s.modal = nil
	h.s.stopFiles()
}

func TestFindInFilesSearchesAgainAfterTheDebounce(t *testing.T) {
	h := findHarness(t, map[string]string{"irq.asm": "jmp start\njmp other\n"})
	h.s.openFind(true, true)
	h.frame()
	h.frame()
	b := &h.s.fb
	b.find.SetText("start")
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done })
	// Typing a new pattern runs the search by itself, once the keys rest.
	b.find.SetText("other")
	h.s.findChanged()
	h.s.filesSchedule()
	h.waitFor("the new search", func() bool {
		return b.ff.run != nil && b.ff.st.Done && b.ff.m.SameAs(b.m) && b.ff.st.Matches == 1 && len(b.ff.files) == 1 && len(b.ff.files[0].Hits) == 1 && b.ff.files[0].Hits[0].Line == 2
	})
	if !b.ff.due.IsZero() {
		t.Error("the search is still due")
	}
	h.s.stopFiles()
}

// With several carets the status bar says how many; a click on the part goes
// back to one.
func TestStatusBarShowsCaretCount(t *testing.T) {
	h := findHarness(t, nil)
	has := func() (sbSeg, bool) {
		segs, _, _ := h.s.rightSegs()
		for _, g := range segs {
			if g.id == "carets" {
				return g, true
			}
		}
		return sbSeg{}, false
	}
	if _, ok := has(); ok {
		t.Fatal("a caret count with one caret")
	}
	h.pressCmd(ide.CmdEditFind)
	h.s.fb.find.SetText("lda")
	h.frame()
	h.frame()
	h.s.runCommand(ide.CmdEditFindSelectAll)
	g, ok := has()
	if !ok || g.text != "2 cursors" {
		t.Fatalf("part %+v %v", g, ok)
	}
	g.act()
	if h.s.ed.CaretCount() != 1 {
		t.Fatalf("%d carets after the click", h.s.ed.CaretCount())
	}
	if _, ok := has(); ok {
		t.Fatal("the count stays with one caret")
	}
}

// The options Aa, W and .* are kept in the session and come back in a new
// window.
func TestFindOptionsAreRemembered(t *testing.T) {
	h := findHarness(t, nil)
	h.s.toggleOpt(0)
	h.s.toggleOpt(2)
	h.s.togglePreserve()
	f := h.s.sess.Find
	if f == nil || !f.Case || f.Word || !f.Regex || !f.Keep {
		t.Fatalf("session %+v", f)
	}
	h.s.fb.opts, h.s.fb.preserve = search.Options{}, false
	h.s.findLoad()
	if o := h.s.fb.opts; !o.Case || o.Word || !o.Regex || !h.s.fb.preserve {
		t.Fatalf("loaded %+v keep %v", o, h.s.fb.preserve)
	}
}

// Up in the find field walks back through what was searched for, Down comes
// forward and ends at what was typed.
func TestFindHistoryUpAndDown(t *testing.T) {
	h := findHarness(t, nil)
	h.pressCmd(ide.CmdEditFind)
	b := &h.s.fb
	for _, w := range []string{"lda", "ldx", "start"} {
		b.find.SetText(w)
		h.frame()
		h.frame()
		h.press(key.NameReturn, 0)
	}
	if got := h.s.sess.Find.History; len(got) != 3 || got[0] != "start" || got[2] != "lda" {
		t.Fatalf("history %v", got)
	}
	b.find.SetText("draft")
	h.frame()
	h.frame()
	want := []string{"start", "ldx", "lda", "lda"}
	for _, w := range want {
		h.press(key.NameUpArrow, 0)
		if b.find.Text() != w {
			t.Fatalf("Up: %q, want %q", b.find.Text(), w)
		}
		h.frame()
	}
	for _, w := range []string{"ldx", "start", "draft"} {
		h.press(key.NameDownArrow, 0)
		if b.find.Text() != w {
			t.Fatalf("Down: %q, want %q", b.find.Text(), w)
		}
		h.frame()
	}
}
