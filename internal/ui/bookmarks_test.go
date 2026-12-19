package ui

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func bmProject(t *testing.T, lang string) *harness {
	return memProject(t, lang, map[string]string{
		"main.asm":     "\t* = $0801\nstart\tjsr util\n\tjmp start\n\tnop\n",
		"lib/util.asm": "util\tinx\n\tiny\n\trts\n",
	}, "main.asm")
}

// atLine puts the caret on a 1-based line of the shown file.
func (h *harness) atLine(n int) {
	h.t.Helper()
	h.s.ed.SetCaret(h.s.doc.Buf.LineStart(n - 1))
	h.frame()
}

func (h *harness) bm() *ide.Bookmarks { return &h.s.ctl.Bookmarks }

func TestBookmarkToggleNameNextPrevAcrossFiles(t *testing.T) {
	h := bmProject(t, "en")
	h.atLine(2)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.atLine(4)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	if h.bm().Len() != 2 || !h.bm().Has("main.asm", 2) {
		t.Fatalf("%+v", h.bm().List())
	}
	if !strings.Contains(h.s.status, "main.asm:4") {
		t.Fatalf("no feedback: %q", h.s.status)
	}
	// A bookmark in the other file, with a name from the prompt.
	h.s.openFileLine("lib/util.asm", 2, 0)
	h.frame()
	h.s.runCommand(ide.CmdEditNameBookmark)
	h.s.gfx.ask.submit("loop top")
	h.s.gfx.ask = nil
	if b, ok := h.bm().Get("lib/util.asm", 2); !ok || b.Name != "loop top" {
		t.Fatalf("%+v", h.bm().List())
	}
	// Order: lib/util.asm:2, main.asm:2, main.asm:4. From util:2 the next
	// goes to main.asm:2, then :4, then wraps to util.
	h.s.runCommand(ide.CmdGoNextBookmark)
	h.frame()
	if !strings.HasSuffix(h.s.doc.Path, "main.asm") {
		t.Fatal(h.s.doc.Path)
	}
	if l, _ := h.s.fgroup().cur().ed.Caret(); l != 1 {
		t.Fatalf("line %d", l+1)
	}
	h.s.runCommand(ide.CmdGoNextBookmark)
	h.s.runCommand(ide.CmdGoNextBookmark)
	h.frame()
	if !strings.HasSuffix(h.s.doc.Path, "util.asm") {
		t.Fatalf("no wrap: %s", h.s.doc.Path)
	}
	h.s.runCommand(ide.CmdGoPrevBookmark)
	h.frame()
	if l, _ := h.s.fgroup().cur().ed.Caret(); !strings.HasSuffix(h.s.doc.Path, "main.asm") || l != 3 {
		t.Fatalf("prev wrap: %s line %d", h.s.doc.Path, l+1)
	}
	// Toggle off.
	h.s.runCommand(ide.CmdEditToggleBookmark)
	if h.bm().Has("main.asm", 4) {
		t.Fatal("toggle did not remove")
	}
}

func TestBookmarkFollowsEditsAndDeletedLineSaysSo(t *testing.T) {
	h := bmProject(t, "en")
	h.atLine(3)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.atLine(1)
	h.s.doc.Buf.Edit(0, 0, []byte("; a\n; b\n"), 0)
	if !h.bm().Has("main.asm", 5) {
		t.Fatalf("did not move: %+v", h.bm().List())
	}
	// Delete lines 4 and 5 (the bookmarked one is joined).
	buf := h.s.doc.Buf
	buf.Edit(buf.LineStart(3), buf.LineStart(5), nil, 0)
	if h.bm().Len() != 0 {
		t.Fatalf("kept %+v", h.bm().List())
	}
	if !strings.Contains(h.s.status, "1 bookmark") {
		t.Fatalf("status %q", h.s.status)
	}
}

func TestBookmarkClearUndoAndDisabledReasons(t *testing.T) {
	h := bmProject(t, "en")
	for _, c := range []ide.Command{ide.CmdGoNextBookmark, ide.CmdGoPrevBookmark, ide.CmdEditClearBookmarks} {
		if on, _ := h.s.cmdState(c); on {
			t.Fatalf("%s enabled with no bookmarks", c)
		}
		if r := h.s.specificReason(c); r != "no bookmarks yet" {
			t.Fatalf("%s reason %q", c, r)
		}
	}
	if on, _ := h.s.cmdState(ide.CmdViewBookmarks); !on {
		t.Fatal("the list must always open")
	}
	h.atLine(2)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.atLine(3)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.s.runCommand(ide.CmdEditClearBookmarks)
	if h.bm().Len() != 0 {
		t.Fatal("not cleared")
	}
	var undo func()
	for _, tt := range h.s.toasts.list {
		if tt.key == "bookmarks" && len(tt.acts) == 1 {
			undo = tt.acts[0].act
		}
	}
	if undo == nil {
		t.Fatal("no Undo toast")
	}
	undo()
	if h.bm().Len() != 2 {
		t.Fatalf("undo gave %d", h.bm().Len())
	}
}

func TestBookmarkSessionRoundTripAndEscape(t *testing.T) {
	root := demoProject(t)
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Path: root, Config: cfg})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	h.bm().Set("src/irq.asm", 2, "irq")
	h.bm().Toggle("src/main.asm", 3)
	h.bm().Toggle("/elsewhere/x.asm", 1) // session only
	h.s.saveSession()
	h2 := newHarnessOpts(t, Options{Config: cfg})
	h2.waitFor("restored", func() bool { return h2.s.wsLoaded && h2.s.ctl.Bookmarks.Len() > 0 })
	got := h2.s.ctl.Bookmarks.List()
	if len(got) != 2 || got[0].File != "src/irq.asm" || got[0].Name != "irq" || got[1].Line != 3 {
		t.Fatalf("%+v", got)
	}
}

func TestBookmarkPanelEmptyListAndNarrow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := bmProject(t, lang)
		h.s.runCommand(ide.CmdViewBookmarks)
		var seen []string
		textSpy = func(s string) { seen = append(seen, s) }
		h.frame()
		textSpy = nil
		all := strings.Join(seen, "|")
		want := "Alt+Shift+H"
		if h.s.keymap.Shortcut(ide.CmdEditToggleBookmark) == "" {
			t.Fatal("no key")
		}
		if !strings.Contains(all, h.s.keymap.Shortcut(ide.CmdEditToggleBookmark)) {
			t.Errorf("%s: the empty state does not name the key (%s): %q", lang, want, all)
		}
		h.atLine(2)
		h.s.runCommand(ide.CmdEditNameBookmark)
		h.s.gfx.ask.submit("first")
		h.s.gfx.ask = nil
		h.atLine(3)
		h.s.runCommand(ide.CmdEditToggleBookmark)
		for _, size := range []image.Point{{600, 400}, {1100, 640}, {3000, 1500}} {
			h.size = size
			h.frame()
		}
		if p := &h.s.bm; len(p.list) != 2 {
			t.Fatalf("%s: list %d", lang, len(p.list))
		}
		// Keyboard: Down selects the second, Delete removes it (Undo toast),
		// Enter jumps, Escape closes.
		h.press(key.NameDownArrow, 0)
		h.press(key.NameDeleteForward, 0)
		h.frame()
		if h.bm().Len() != 1 {
			t.Fatalf("%s: Delete left %d", lang, h.bm().Len())
		}
		h.press(key.NameReturn, 0)
		h.frame()
		h.press(key.NameEscape, 0)
		h.frame()
		if h.s.bm.visible {
			t.Fatalf("%s: Escape left the panel", lang)
		}
	}
}

func TestBookmarkCommandsAreInMenusAndTitled(t *testing.T) {
	h := bmProject(t, "pl")
	for _, c := range []ide.Command{ide.CmdEditToggleBookmark, ide.CmdEditNameBookmark, ide.CmdEditClearBookmarks, ide.CmdViewBookmarks, ide.CmdGoNextBookmark, ide.CmdGoPrevBookmark} {
		if s := h.s.cmdTitle(c); s == "" || strings.HasPrefix(s, "cmd_") {
			t.Errorf("%s title %q", c, s)
		}
	}
	if h.s.cmdTitle(ide.CmdViewBookmarks) != "Zakładki w kodzie" {
		t.Fatal(h.s.cmdTitle(ide.CmdViewBookmarks))
	}
}

func TestBookmarkGutterMenuAndClick(t *testing.T) {
	h := bmProject(t, "en")
	items := h.s.gutterMenu(h.s.cur, 1)
	found := 0
	for _, it := range items {
		if it.label == "Toggle Bookmark" || it.label == "Name Bookmark…" {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("gutter menu has %d bookmark rows", found)
	}
	h.s.toggleBookmark(h.s.cur, 2)
	if !h.s.bookmarkAt(h.s.cur, 1) || h.s.bookmarkAt(h.s.cur, 0) {
		t.Fatal("bookmarkAt")
	}
}

// The list never waits on the disk: a row has no line text until the
// background read of its file is done, then the window is woken.
func TestBookmarkPreviewLoadsInTheBackground(t *testing.T) {
	h := bmProject(t, "en")
	h.bm().Toggle("lib/util.asm", 2) // not open
	release := make(chan struct{})
	old := bmReadLines
	bmReadLines = func(path string) []string {
		<-release
		return readSmallLines(path)
	}
	defer func() { bmReadLines = old }()
	woken := make(chan struct{}, 4)
	h.s.wake = func() { woken <- struct{}{} }
	h.s.runCommand(ide.CmdViewBookmarks) // returns although the read is held back
	h.frame()
	b, _ := h.bm().Get("lib/util.asm", 2)
	if got := h.s.bmPreview(b); got != "" {
		t.Fatalf("preview before the read: %q", got)
	}
	close(release)
	<-woken
	h.frame()
	if got := h.s.bmPreview(b); got != "iny" {
		t.Fatalf("preview %q", got)
	}
}

// TestBookmarkTitleDoesNotRepeat checks that the panel title is the count
// alone: the panel's own name is not said twice.
func TestBookmarkTitleDoesNotRepeat(t *testing.T) {
	for lang, want := range map[string]string{"en": "3 bookmarks", "pl": "3 zakładki w kodzie"} {
		h := bmProject(t, lang)
		got := h.s.tr.TF("bm_title", map[string]any{"Count": h.s.bmCount(3)})
		if got != want {
			t.Errorf("%s: title %q, want %q", lang, got, want)
		}
	}
}
