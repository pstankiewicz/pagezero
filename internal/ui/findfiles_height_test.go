package ui

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func filesRig(t *testing.T, size image.Point) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": strings.Repeat("\tlda #2\n", 40)})
	h := newHarnessOpts(t, Options{Config: &ide.UserConfig{Dir: t.TempDir()}, Path: filepath.Join(root, "src", "main.asm")})
	h.size = size
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.openFind(false, true)
	for range 4 {
		h.frame()
	}
	b := &h.s.fb
	b.find.SetText("lda")
	h.s.startFiles()
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done && len(b.ff.files) > 0 })
	h.frame()
	h.frame()
	return h
}

// The Find in Files list uses the height it has: in a short window it shows
// fewer rows (like References and Bookmarks) instead of being cut off at the
// bottom, and in a tall one the usual rows.
func TestFindFilesListShrinksInShortWindow(t *testing.T) {
	tall := filesRig(t, image.Pt(900, 800))
	if got := tall.s.fb.ff.fileRows(); got != findFileRows {
		t.Fatalf("tall window: %d rows, want %d", got, findFileRows)
	}
	short := filesRig(t, image.Pt(900, 330))
	f := &short.s.fb.ff
	if f.fileRows() >= findFileRows || f.fileRows() < 1 {
		t.Fatalf("short window: %d rows, want fewer than %d", f.fileRows(), findFileRows)
	}
	short.s.revealRow(30)
	if f.top+f.fileRows() <= 30 {
		t.Fatalf("row 30 not revealed: top %d rows %d", f.top, f.fileRows())
	}
}

// With the find bar under the result tabs its own X is not drawn, but the
// tab's X stays in the Tab ring: Tab reaches it and Enter closes the bar.
func TestFindBarUnderTabsKeepsCloseInRing(t *testing.T) {
	h := filesRig(t, image.Pt(1000, 800))
	s := h.s
	s.runCommand(ide.CmdViewBookmarks)
	s.showResult(resFind)
	for range 4 {
		h.frame()
	}
	b := &s.fb
	if s.res.tabH == 0 {
		t.Fatal("no tab row")
	}
	if b.tabClose <= 0 {
		t.Fatalf("no close stop under the tabs (stop %d)", b.tabClose)
	}
	b.find.SetText("lda")
	h.frame()
	for i := 0; i <= b.ring.n && b.ring.cur != b.tabClose; i++ {
		h.tab(1, 0)
	}
	if b.ring.cur != b.tabClose {
		t.Fatalf("Tab never reaches the close stop %d (at %d of %d)", b.tabClose, b.ring.cur, b.ring.n)
	}
	h.press(key.NameReturn, 0)
	h.frame()
	if b.open {
		t.Fatal("Enter on the close stop did not close the find bar")
	}
}
