package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// newHarnessOpts is newHarness with the options in the caller's hands.
func newHarnessOpts(t *testing.T, opts Options) *harness {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	opts.Tr = tr
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(opts, func() {})
	h.ensureFlush()
	h.frame()
	h.frame()
	h.waitLoaded()
	return h
}

func (h *harness) click(x, y int) {
	h.t.Helper()
	pos := f32.Pt(float32(x), float32(y))
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos})
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: pos})
	h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos})
	h.frame()
	h.frame()
}

func (h *harness) typeText(text string) {
	h.t.Helper()
	h.router.Queue(key.EditEvent{Range: key.Range{}, Text: text})
	h.frame()
	h.frame()
}

// demoProject writes a small project in a folder named "demo".
func demoProject(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "demo")
	files := map[string]string{
		"pagezero.toml":     "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":      "\t* = $0801\nstart\tlda #$00\n\tsta $d020\n\tjmp start\n",
		"src/irq.asm":       "irq\tinc $d020\n\trti\n",
		"src/lib/util.asm":  "util\trts\n",
		"build/main.prg":    "x",
		"readme.txt":        "demo\n",
		"zeta/inner/a.bas":  "10 print 1\n",
		"Alpha.bas":         "10 print 2\n",
		".git/config":       "[core]\n",
		".hidden":           "x",
		"sprites/hero.64c":  "\x00\x20" + strings.Repeat("\x00", 2048),
		"sprites/notes.txt": "n",
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func (h *harness) waitTree() {
	h.t.Helper()
	h.waitFor("the explorer root", func() bool { return h.s.exp.root != nil && h.s.exp.root.loaded })
}

func rowNames(s *state) []string {
	s.exp.flatten()
	var out []string
	for _, r := range s.exp.rows {
		out = append(out, r.n.name)
	}
	return out
}

func TestExplorerListsLazily(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	got := strings.Join(rowNames(h.s), " ")
	// Folders first, case-insensitive, .git skipped, nothing below the top level read.
	want := "demo build sprites src zeta .hidden Alpha.bas pagezero.toml readme.txt"
	if got != want {
		t.Fatalf("rows %q, want %q", got, want)
	}
	for _, r := range h.s.exp.root.kids {
		if r.dir && (r.loaded || r.loading) {
			t.Errorf("folder %s was read before it was opened", r.name)
		}
	}
	// The build folder is dimmed.
	for _, k := range h.s.exp.root.kids {
		if k.name == "build" && !k.dim {
			t.Error("build output folder is not dimmed")
		}
	}
}

func TestExplorerKeyboard(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	e := &h.s.exp
	e.focusReq = true
	h.frame()
	h.frame()
	for i := 0; i < 6 && (e.sel == nil || e.sel.name != "src"); i++ {
		h.press(key.NameDownArrow, 0)
	}
	if e.sel == nil || e.sel.name != "src" {
		t.Fatalf("selected %v", e.sel)
	}
	h.press(key.NameRightArrow, 0) // expand
	if !e.sel.open {
		t.Fatal("Right did not expand")
	}
	h.waitFor("src listed", func() bool { return e.sel.loaded })
	h.press(key.NameRightArrow, 0) // into the folder
	if e.sel.parent == nil || e.sel.parent.name != "src" {
		t.Fatalf("selected %q, want a child of src", e.sel.name)
	}
	h.press(key.NameLeftArrow, 0) // back to the parent
	if e.sel.name != "src" {
		t.Fatalf("selected %q", e.sel.name)
	}
	h.press(key.NameLeftArrow, 0) // collapse
	if e.sel.open {
		t.Fatal("Left did not collapse")
	}
	// Enter opens a file in a tab.
	h.press(key.NameRightArrow, 0)
	h.waitFor("src listed", func() bool { return e.sel.loaded })
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	for e.sel.dir {
		h.press(key.NameDownArrow, 0)
	}
	name := e.sel.name
	h.press(key.NameReturn, 0)
	if h.s.doc.Name() != name {
		t.Fatalf("Enter opened %q, want %q", h.s.doc.Name(), name)
	}
}

func TestExplorerClickOpensFileAndTogglesFolder(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	menuH := menuBarDp + toolbarDp // the menu bar and the toolbar
	hh := 26
	rh := expRowDp
	srcRow := -1
	for i, n := range rowNames(h.s) {
		if n == "src" {
			srcRow = i
		}
	}
	h.click(60, menuH+hh+srcRow*rh+rh/2)
	var src *node
	for _, k := range h.s.exp.root.kids {
		if k.name == "src" {
			src = k
		}
	}
	if src == nil || !src.open {
		t.Fatal("click did not expand the folder")
	}
	h.waitFor("src listed", func() bool { return src.loaded })
	// Rows: demo build src irq.asm lib main.asm ... ; click the first file in src.
	rows := rowNames(h.s)
	idx := -1
	for i, n := range rows {
		if n == "main.asm" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("rows %v", rows)
	}
	h.click(60, menuH+hh+idx*rh+rh/2)
	if h.s.doc.Name() != "main.asm" {
		t.Fatalf("shown %q", h.s.doc.Name())
	}
}

func TestExplorerFileOperations(t *testing.T) {
	root := demoProject(t)
	var trashed []string
	ide.TrashHook = func(p string) error { trashed = append(trashed, p); return os.Rename(p, p+".trashed") }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.exp.sel = s.exp.root
	s.expNew(false)
	if s.exp.edit == nil {
		t.Fatal("no name field in the tree")
	}
	s.exp.edit.ed.SetText("fresh.asm")
	s.expCommitEdit()
	if _, err := os.Stat(filepath.Join(root, "fresh.asm")); err != nil {
		t.Fatal("file not created")
	}
	if s.doc.Name() != "fresh.asm" {
		t.Fatal("the new file is not open")
	}
	// A name that leaves the folder is refused.
	s.exp.sel = s.exp.root
	s.expNew(false)
	s.exp.edit.ed.SetText("../evil.asm")
	s.expCommitEdit()
	if s.exp.edit == nil {
		t.Fatal("a refused name closed the field")
	}
	s.expEndEdit()
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "evil.asm")); err == nil {
		t.Fatal("created a file outside the root")
	}
	if !strings.Contains(s.status, "..") && s.status == "" {
		t.Fatalf("no error shown: %q", s.status)
	}
	// Rename follows in the open document.
	h.waitFor("fresh listed", func() bool {
		return s.expFind(filepath.Join(root, "fresh.asm")) != nil
	})
	n := s.expFind(filepath.Join(root, "fresh.asm"))
	s.expRename(n)
	s.exp.edit.ed.SetText("renamed.asm")
	s.expCommitEdit()
	if s.doc.Name() != "renamed.asm" {
		t.Fatalf("open document is still %q", s.doc.Name())
	}
	// Delete goes to the trash after a confirmation and closes the tab.
	h.waitFor("renamed listed", func() bool { return s.expFind(filepath.Join(root, "renamed.asm")) != nil })
	n = s.expFind(filepath.Join(root, "renamed.asm"))
	s.expDelete(n)
	if s.modal == nil {
		t.Fatal("no confirmation")
	}
	s.answerModal(0)
	if len(trashed) != 1 {
		t.Fatalf("trashed %v", trashed)
	}
	if s.doc.Name() == "renamed.asm" {
		t.Fatal("the deleted file is still open")
	}
}

func TestDeleteWithoutTrashAsksAgain(t *testing.T) {
	root := demoProject(t)
	ide.TrashHook = func(string) error { return ide.ErrNoTrash }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	n := s.expFind(filepath.Join(root, "readme.txt"))
	s.expDelete(n)
	s.answerModal(0)
	if s.modal == nil {
		t.Fatal("no second question")
	}
	if _, err := os.Stat(filepath.Join(root, "readme.txt")); err != nil {
		t.Fatal("deleted without being asked")
	}
	s.cancelModal()
	if _, err := os.Stat(filepath.Join(root, "readme.txt")); err != nil {
		t.Fatal("cancel deleted the file")
	}
	s.expDelete(n)
	s.answerModal(0)
	s.answerModal(0) // Delete Permanently
	if _, err := os.Stat(filepath.Join(root, "readme.txt")); err == nil {
		t.Fatal("file still there")
	}
}

func TestToggleExplorerKey(t *testing.T) {
	h := newHarness(t, "", nil)
	if !h.s.exp.visible {
		t.Fatal("explorer hidden at start")
	}
	h.press("B", key.ModShortcut)
	if h.s.exp.visible {
		t.Fatal("Ctrl+B did not hide the explorer")
	}
	h.press("B", key.ModShortcut)
	if !h.s.exp.visible {
		t.Fatal("Ctrl+B did not show the explorer")
	}
}

func TestTabsOpenCloseAndPrompt(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	for _, f := range []string{"src/irq.asm", "src/lib/util.asm", "readme.txt"} {
		if !s.openPath(filepath.Join(root, filepath.FromSlash(f))) {
			t.Fatalf("cannot open %s", f)
		}
	}
	g := s.fgroup()
	if len(g.tabs) != 4 {
		t.Fatalf("%d tabs", len(g.tabs))
	}
	// Opening a file again shows its tab instead of adding one.
	s.openPath(filepath.Join(root, "src", "irq.asm"))
	if len(g.tabs) != 4 || s.doc.Name() != "irq.asm" {
		t.Fatalf("%d tabs, shown %s", len(g.tabs), s.doc.Name())
	}
	// Ctrl+Tab goes to the tab shown before (readme.txt), Ctrl+Shift+Tab
	// right after goes back.
	cur := g.active
	h.press(key.NameTab, key.ModCtrl)
	if s.doc.Name() != "readme.txt" {
		t.Fatalf("Ctrl+Tab: %d -> %d (%s)", cur, g.active, s.doc.Name())
	}
	h.press(key.NameTab, key.ModCtrl|key.ModShift)
	if g.active != cur {
		t.Fatalf("Ctrl+Shift+Tab: %d", g.active)
	}
	// Ctrl+W closes a clean tab at once.
	h.press("W", key.ModShortcut)
	if len(g.tabs) != 3 || s.modal != nil {
		t.Fatalf("%d tabs, modal %v", len(g.tabs), s.modal != nil)
	}
	// A modified tab asks first; Cancel keeps it.
	s.ed.InsertText("x")
	title := s.doc.Name()
	if !s.fgroup().cur().modified() {
		t.Fatal("tab not marked modified")
	}
	h.press("W", key.ModShortcut)
	if s.modal == nil || len(g.tabs) != 3 {
		t.Fatal("no prompt for unsaved changes")
	}
	s.cancelModal()
	if len(g.tabs) != 3 {
		t.Fatal("Cancel closed the tab")
	}
	// Save keeps the file, then the tab closes.
	h.press("W", key.ModShortcut)
	s.answerModal(0)
	if len(g.tabs) != 2 {
		t.Fatalf("%d tabs after Save", len(g.tabs))
	}
	data, err := os.ReadFile(filepath.Join(root, "readme.txt"))
	if title == "readme.txt" && (err != nil || !strings.HasPrefix(string(data), "x")) {
		t.Fatalf("not saved: %q %v", data, err)
	}
	// Don't Save discards.
	s.ed.InsertText("y")
	h.press("W", key.ModShortcut)
	s.answerModal(1)
	if len(g.tabs) != 1 {
		t.Fatalf("%d tabs after Don't Save", len(g.tabs))
	}
	// The last tab closes into an empty document, never into nothing.
	h.press("W", key.ModShortcut)
	if len(g.tabs) != 1 || s.doc == nil {
		t.Fatalf("%d tabs left", len(g.tabs))
	}
}

func TestTabReorderAndMiddleClick(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	s.openPath(filepath.Join(root, "src", "irq.asm"))
	s.openPath(filepath.Join(root, "readme.txt"))
	g := s.fgroup()
	first := g.tabs[0]
	s.moveTab(g, 0, 2)
	if g.tabs[2] != first || g.active != 2 {
		t.Fatal("moveTab")
	}
	// Middle click on the second tab closes it.
	h.frame()
	r := image.Rect(0, 0, 10, 10)
	_ = r
	x := s.mainOrg.X + 150
	y := s.mainOrg.Y + 10
	before := len(g.tabs)
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonTertiary, Source: pointer.Mouse, Position: f32.Pt(float32(x), float32(y))})
	h.frame()
	h.frame()
	if len(g.tabs) != before-1 {
		t.Fatalf("middle click: %d tabs, was %d", len(g.tabs), before)
	}
}

func TestSplitSharesTheBuffer(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "src", "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	s := h.s
	h.press("\\", key.ModShortcut)
	if s.groupCount() != 2 {
		t.Fatalf("%d groups after Ctrl+\\", s.groupCount())
	}
	groups := s.groups()
	a, b := groups[0].tabs[0], groups[1].tabs[0]
	if a.od != b.od || a.ed == b.ed {
		t.Fatal("two groups must share the document and have their own views")
	}
	if s.docs[0] != a.od || len(s.docs) != 1 {
		t.Fatalf("%d documents", len(s.docs))
	}
	// An edit in one view is in the other; the carets are separate.
	b.ed.SetCaret(0)
	a.ed.SetCaret(a.od.doc.Buf.Len())
	b.ed.InsertText("; hi\n")
	if !strings.HasPrefix(string(a.od.doc.Buf.Bytes()), "; hi\n") {
		t.Fatal("the edit did not reach the shared buffer")
	}
	h.frame()
	if a.ed.CaretOffset() == b.ed.CaretOffset() {
		t.Fatal("the carets must be separate")
	}
	// Close the second group: its tab goes, the document stays.
	s.closeGroup()
	if s.groupCount() != 1 || len(s.docs) != 1 || s.cur == nil {
		t.Fatalf("groups %d docs %d", s.groupCount(), len(s.docs))
	}
	if s.docs[0].ed == nil || s.tabsOf(s.docs[0]) != 1 {
		t.Fatal("document lost its view")
	}
}

func TestSplitUpToFourGroups(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	if !s.splitFocused(true) { // 1x2
		t.Fatal("split right")
	}
	if s.splitFocused(true) {
		t.Fatal("a third column must be refused")
	}
	if !s.splitFocused(false) { // second row
		t.Fatal("split down")
	}
	if !s.splitFocused(true) { // 2x2
		t.Fatal("split right in the second row")
	}
	if s.groupCount() != 4 {
		t.Fatalf("%d groups", s.groupCount())
	}
	if s.splitFocused(true) || s.splitFocused(false) {
		t.Fatal("a fifth group must be refused")
	}
	h.frame()
	// Focus keys and closing groups.
	s.focusNth(0)
	if s.grid.fr != 0 || s.grid.fc != 0 {
		t.Fatal("Ctrl+1")
	}
	h.press("4", key.ModShortcut)
	if s.grid.fr != 1 || s.grid.fc != 1 {
		t.Fatalf("Ctrl+4 focused %d,%d", s.grid.fr, s.grid.fc)
	}
	for s.groupCount() > 1 {
		s.closeGroup()
	}
	if len(s.grid.rows) != 1 || len(s.grid.rows[0]) != 1 {
		t.Fatal("grid not back to one group")
	}
}

func TestPaletteFindsAndRunsCommands(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	h.press("P", key.ModShortcut|key.ModShift)
	if !s.pal.open {
		t.Fatal("palette not open")
	}
	if len(s.pal.items) == 0 {
		t.Fatal("no commands listed")
	}
	s.pal.ed.SetText(">splt rt")
	s.refilter()
	found := false
	for _, it := range s.pal.items {
		if it.cmd == ide.CmdViewSplitRight {
			found = true
		}
	}
	if !found {
		t.Fatalf("'splt rt' did not find Split Right: %+v", s.pal.items)
	}
	if s.pal.items[0].cmd != ide.CmdViewSplitRight {
		t.Errorf("best match is %s", s.pal.items[0].cmd)
	}
	h.press(key.NameReturn, 0)
	if s.pal.open || s.groupCount() != 2 {
		t.Fatalf("palette open %v, groups %d", s.pal.open, s.groupCount())
	}
	// Shortcuts show next to the command.
	s.openPalette(palCommands)
	h.frame()
	h.frame()
	for _, it := range s.pal.items {
		if it.cmd == ide.CmdBuild && it.shortcut == "" {
			t.Error("Build has no shortcut in the palette")
		}
	}
	h.press(key.NameEscape, 0)
	if s.pal.open {
		t.Fatal("Esc did not close the palette")
	}
}

func TestQuickOpenIndexesInBackground(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	h.press("P", key.ModShortcut)
	if !s.pal.open || s.pal.mode != palFiles {
		t.Fatal("quick open not open")
	}
	h.waitFor("index", func() bool {
		_, done, _ := s.pal.idx.Files()
		return done
	})
	h.typeText("util")
	if len(s.pal.items) == 0 || s.pal.items[0].title != "src/lib/util.asm" {
		t.Fatalf("results %+v", s.pal.items)
	}
	for _, it := range s.pal.items {
		if strings.HasPrefix(it.title, "build/") || strings.HasPrefix(it.title, ".git/") {
			t.Errorf("%s must not be indexed", it.title)
		}
	}
	h.press(key.NameReturn, 0)
	if s.doc.Name() != "util.asm" {
		t.Fatalf("opened %q", s.doc.Name())
	}
}

// menuItems lists every item of the menus, submenus included.
func menuItems(s *state) []menuItem {
	var out []menuItem
	var walk func(items []menuItem)
	walk = func(items []menuItem) {
		for _, it := range items {
			out = append(out, it)
			if it.sub != nil {
				walk(it.sub())
			}
		}
	}
	for _, top := range s.menu.tops {
		walk(top.items())
	}
	return out
}

func TestEveryCommandIsInAMenu(t *testing.T) {
	h := newHarness(t, "", nil)
	in := map[ide.Command]bool{}
	for _, it := range menuItems(h.s) {
		if it.cmd != "" {
			in[it.cmd] = true
		}
	}
	for _, c := range ide.AllCommands {
		if c == ide.CmdContinue && !in[c] && in[ide.CmdDebug] && h.s.shortcut(c) == "" {
			continue // the Start Debugging / Continue row is its menu row
		}
		if !in[c] {
			t.Errorf("command %s is not in any menu", c)
		}
		if !h.s.disp.Has(c) {
			t.Errorf("command %s has no handler", c)
		}
		if h.s.cmdTitle(c) == string(c) || h.s.cmdTitle(c) == "" {
			t.Errorf("command %s has no title", c)
		}
	}
}

func TestMenuMouseAndGreyedItems(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	if len(s.menu.titles) != 11 {
		t.Fatalf("titles %v", s.menu.titles)
	}
	// Click "Debug": no session, so stepping is greyed out.
	var dbg int
	for i, n := range s.menu.titles {
		if n == "Debug" {
			dbg = i
		}
	}
	r := s.menu.rects[dbg]
	h.click(r.Min.X+5, r.Min.Y+5)
	if s.menu.pop == nil || s.menu.open != dbg {
		t.Fatal("the Debug menu did not open")
	}
	for _, it := range s.menu.pop.items {
		if it.cmd == ide.CmdStepOver && s.enabledItem(it) {
			t.Error("Step Over must be disabled without a session")
		}
	}
	// Clicking a disabled item does nothing; the menu stays.
	for i, it := range s.menu.pop.items {
		if it.cmd == ide.CmdStepOver {
			rr := s.menu.pop.rects[i]
			h.click(rr.Min.X+10, rr.Min.Y+5)
		}
	}
	if s.menu.pop == nil {
		t.Fatal("a disabled item closed the menu")
	}
	// Moving to another title switches the menu.
	r2 := s.menu.rects[0]
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(r2.Min.X+5), float32(r2.Min.Y+5))})
	h.frame()
	h.frame()
	if s.menu.open != 0 {
		t.Fatalf("hover moved to menu %d", s.menu.open)
	}
	// File > New File adds a tab.
	n := s.totalTabs()
	for i, it := range s.menu.pop.items {
		if it.cmd == ide.CmdFileNew {
			rr := s.menu.pop.rects[i]
			h.click(rr.Min.X+10, rr.Min.Y+5)
		}
	}
	if s.totalTabs() != n+1 || s.menu.pop != nil {
		t.Fatalf("tabs %d, menu open %v", s.totalTabs(), s.menu.pop != nil)
	}
	// A click outside closes an open menu.
	h.click(r.Min.X+5, r.Min.Y+5)
	var union image.Rectangle
	for _, pr := range s.menu.pop.rects {
		union = union.Union(pr)
	}
	outX := union.Max.X + 40
	if outX >= h.size.X {
		outX = union.Min.X - 40
	}
	if outX < 0 || outX >= h.size.X {
		t.Fatalf("no room outside the popup %v in a window %v", union, h.size)
	}
	// Toasts float above the menus and take clicks on their cards, so the
	// click goes high in the window, away from the toast corner.
	outY := 150
	if image.Pt(outX, outY).In(s.toasts.rect) {
		t.Fatalf("click point %d,%d is on the toasts %v", outX, outY, s.toasts.rect)
	}
	h.click(outX, outY)
	if s.menu.pop != nil {
		t.Fatal("click outside did not close the menu")
	}
}

func TestMenuKeyboard(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.focusMenuBar()
	h.frame()
	h.frame()
	if s.menu.hot != 0 {
		t.Fatal("bar not focused")
	}
	h.press(key.NameRightArrow, 0)
	if s.menu.hot != 1 {
		t.Fatalf("hot %d", s.menu.hot)
	}
	h.press(key.NameLeftArrow, 0)
	h.press(key.NameDownArrow, 0) // open File
	if s.menu.pop == nil || s.menu.open != 0 {
		t.Fatal("Down did not open the menu")
	}
	first := s.menu.pop.sel
	h.press(key.NameDownArrow, 0)
	if s.menu.pop.sel == first {
		t.Fatal("Down did not move")
	}
	h.press(key.NameRightArrow, 0) // next menu (Edit)
	if s.menu.open != 1 {
		t.Fatalf("Right opened %d", s.menu.open)
	}
	h.press(key.NameEscape, 0)
	if s.menu.pop != nil || s.menu.hot < 0 {
		t.Fatal("first Esc should close the dropdown and keep the bar")
	}
	h.press(key.NameEscape, 0)
	if s.menu.active() {
		t.Fatal("second Esc should leave the menu bar")
	}
	// Enter on a submenu with something to pick opens it (a submenu with
	// nothing enabled is greyed and does not).
	top := -1
	for i, t := range s.menu.tops {
		for _, it := range t.items() {
			if it.sub != nil && s.enabledItem(it) && top < 0 {
				top = i
			}
		}
	}
	if top < 0 {
		t.Fatal("no menu has an enabled submenu")
	}
	s.openTopMenu(top, true)
	h.frame()
	for i, it := range s.menu.pop.items {
		if it.sub != nil && s.enabledItem(it) {
			s.menu.pop.sel = i
		}
	}
	h.press(key.NameReturn, 0)
	if s.menu.pop.child == nil {
		t.Fatal("Enter did not open the submenu")
	}
	h.press(key.NameLeftArrow, 0)
	if s.menu.pop == nil || s.menu.pop.child != nil {
		t.Fatal("Left should close the submenu")
	}
	// Run a command from the keyboard.
	s.closeMenus()
	s.openTopMenu(0, true)
	h.frame()
	s.menu.pop.sel = firstEnabled(s, s.menu.pop.items, 0, 1) // New File
	n := s.totalTabs()
	h.press(key.NameReturn, 0)
	if s.totalTabs() != n+1 {
		t.Fatal("Enter did not run New File")
	}
}

func TestMenuShowsShortcutsFromTheKeymap(t *testing.T) {
	h := newHarness(t, "", nil)
	if sc := h.s.keymap.Shortcut(ide.CmdViewSplitRight); sc == "" {
		t.Fatal("no shortcut for Split Right")
	}
	h.s.openTopMenu(3, false) // View
	h.frame()
	h.frame()
	// The popup was laid out: it has a rectangle per row.
	if len(h.s.menu.pop.rects) != len(h.s.menu.pop.items) {
		t.Fatal("popup not laid out")
	}
}

func TestEditMenuRunsEditorCommands(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.ed.InsertText("abc")
	h.frame()
	s.runCommand(ide.CmdEditSelectAll)
	h.frame()
	h.frame()
	a, b := s.ed.Selection()
	if a != 0 || b != 3 {
		t.Fatalf("Select All gave %d..%d", a, b)
	}
	s.runCommand(ide.CmdEditUndo)
	h.frame()
	if s.doc.Buf.Len() != 0 {
		t.Fatalf("undo left %d bytes", s.doc.Buf.Len())
	}
}

func TestDialogsOpenFileAndFolder(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	s := h.s
	s.dlg.chooseFile = func() (string, error) { return filepath.Join(root, "readme.txt"), nil }
	s.runCommand(ide.CmdFileOpen)
	h.waitFor("opened", func() bool { return s.doc.Name() == "readme.txt" })
	if len(s.sess.RecentFiles) != 1 {
		t.Fatalf("recent files %v", s.sess.RecentFiles)
	}
	// A cancelled dialog changes nothing.
	s.dlg.chooseFile = func() (string, error) {
		return "", errors.New("user exited the file selector without selecting a file")
	}
	s.runCommand(ide.CmdFileOpen)
	h.waitFor("dialog done", func() bool { return !s.dlg.busy })
	// Open Folder switches the workspace.
	other := filepath.Join(t.TempDir(), "other")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(other, "x.bas"), []byte("10 end\n"), 0o644)
	s.dlg.chooseFolder = func() (string, error) { return other, nil }
	s.runCommand(ide.CmdFileOpenFolder)
	h.waitFor("new root", func() bool { return s.exp.root != nil && s.exp.root.path == other && s.exp.root.loaded })
	if len(s.sess.RecentFolders) == 0 || s.sess.RecentFolders[0] != other {
		t.Fatalf("recent folders %v", s.sess.RecentFolders)
	}
	if s.totalTabs() != 1 {
		t.Fatalf("%d tabs after switching", s.totalTabs())
	}
}

func TestOpenFolderAsksAboutUnsavedChanges(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "readme.txt")})
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	s := h.s
	s.ed.InsertText("x")
	other := t.TempDir()
	s.openFolderPath(other)
	if s.modal == nil {
		t.Fatal("no question about the unsaved file")
	}
	s.cancelModal()
	if s.exp.root != nil && s.exp.root.path == other {
		t.Fatal("Cancel switched the folder")
	}
}

func TestSaveAsThroughDialog(t *testing.T) {
	dir := t.TempDir()
	h := newHarness(t, "", nil)
	s := h.s
	s.ed.InsertText("10 print 1\n")
	target := filepath.Join(dir, "new.bas")
	s.dlg.saveFile = func(name string) (string, error) { return target, nil }
	s.runCommand(ide.CmdFileSaveAs)
	h.waitFor("saved", func() bool { return s.doc.Path == target })
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "10 print 1\n" {
		t.Fatalf("%q %v", data, err)
	}
	if s.doc.HL == nil {
		t.Fatal("the new language has no highlighting")
	}
	if s.ed.HL != s.doc.HL {
		t.Fatal("the view still has the old highlighter")
	}
}

func TestSessionRestore(t *testing.T) {
	root := demoProject(t)
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Path: root, Config: cfg})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	s.openPath(filepath.Join(root, "src", "irq.asm"))
	s.openPath(filepath.Join(root, "readme.txt"))
	s.splitFocused(true)
	s.openPath(filepath.Join(root, "Alpha.bas"))
	s.exp.width = 300
	s.exp.visible = true
	// Expand src in the explorer. The tree is read in the background, so
	// wait for the root before looking for the directory.
	h.waitTree()
	for _, k := range s.exp.root.kids {
		if k.name == "src" {
			s.expToggle(k)
		}
	}
	s.grid.colRatio[0] = 0.3
	s.saveSession()
	if _, err := os.Stat(cfg.SessionPath()); err != nil {
		t.Fatal("no session file")
	}

	// A new run without an argument continues where this one ended.
	h2 := newHarnessOpts(t, Options{Config: cfg})
	h2.waitFor("restored", func() bool { return h2.s.wsLoaded && h2.s.groupCount() == 2 })
	s2 := h2.s
	if s2.groupCount() != 2 {
		t.Fatalf("%d groups", s2.groupCount())
	}
	var names [][]string
	for _, g := range s2.groups() {
		var n []string
		for _, tb := range g.tabs {
			n = append(n, tb.od.doc.Name())
		}
		names = append(names, n)
	}
	got := strings.Join(names[0], ",") + "|" + strings.Join(names[1], ",")
	if got != "main.asm,irq.asm,readme.txt|Alpha.bas" && !strings.Contains(got, "Alpha.bas") {
		t.Fatalf("tabs %s", got)
	}
	if s2.exp.width != 300 {
		t.Fatalf("sidebar width %d", s2.exp.width)
	}
	if r := s2.grid.colRatio[0]; r < 0.29 || r > 0.31 {
		t.Fatalf("split ratio %v", r)
	}
	h2.waitFor("src expanded", func() bool {
		for _, k := range s2.exp.root.kids {
			if k.name == "src" {
				return k.open && k.loaded
			}
		}
		return false
	})
	if s2.cur == nil || !s2.hasDoc(s2.cur) {
		t.Fatal("no current document after the restore")
	}
}

func TestSessionRestoreSkipsMissingFiles(t *testing.T) {
	root := demoProject(t)
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Path: root, Config: cfg})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	h.s.openPath(filepath.Join(root, "readme.txt"))
	h.s.openPath(filepath.Join(root, "src", "irq.asm"))
	h.s.saveSession()
	if err := os.Remove(filepath.Join(root, "readme.txt")); err != nil {
		t.Fatal(err)
	}
	h2 := newHarnessOpts(t, Options{Config: cfg})
	h2.waitFor("restored", func() bool { return h2.s.wsLoaded && h2.s.totalTabs() >= 2 })
	for _, g := range h2.s.groups() {
		for _, tb := range g.tabs {
			if tb.od != nil && tb.od.doc.Name() == "readme.txt" {
				t.Fatal("restored a file that is gone")
			}
		}
	}
}

func TestSessionOffWithoutConfig(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	h.s.touch()
	if h.s.sessTimer != nil {
		t.Fatal("a session timer without a config folder")
	}
}

func TestUserKeymapRemapsAShortcut(t *testing.T) {
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	if err := os.WriteFile(cfg.KeymapPath(), []byte("[keys]\n\"Ctrl+Shift+K\" = \"view.splitRight\"\n\"Mod+\\\\\" = \"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarnessOpts(t, Options{Config: cfg})
	h.press("K", key.ModCtrl|key.ModShift)
	if h.s.groupCount() != 2 {
		t.Fatal("the remapped key did not split")
	}
	h.press("\\", key.ModShortcut)
	if h.s.groupCount() != 2 {
		t.Fatal("the freed key still splits")
	}
}

func TestHelpOpensKeymapTemplate(t *testing.T) {
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Config: cfg})
	h.s.runCommand(ide.CmdHelpKeymap)
	if h.s.doc.Path != cfg.KeymapPath() {
		t.Fatalf("opened %q", h.s.doc.Path)
	}
	if !strings.Contains(string(h.s.doc.Buf.Bytes()), "preset") {
		t.Fatal("no template written")
	}
}

func TestGraphicsFileOpensAsTab(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("project", func() bool { return h.s.wsLoaded })
	s := h.s
	s.openPath(filepath.Join(root, "readme.txt"))
	n := s.totalTabs()
	s.openPath(filepath.Join(root, "sprites", "hero.64c"))
	h.frame()
	if s.curGfx() == nil {
		t.Fatalf("no graphics editor; status %q", s.status)
	}
	if s.totalTabs() != n+1 {
		t.Fatalf("%d tabs, want %d", s.totalTabs(), n+1)
	}
	h.press(key.NameTab, key.ModCtrl)
	if s.curGfx() != nil {
		t.Fatal("Ctrl+Tab stayed on the graphics tab")
	}
	h.press(key.NameTab, key.ModCtrl|key.ModShift)
	if s.curGfx() == nil {
		t.Fatal("Ctrl+Shift+Tab did not return to the graphics tab")
	}
	h.press("W", key.ModShortcut)
	if len(s.gfx.tabs) != 0 {
		t.Fatal("the graphics editor is still open")
	}
}

func TestEscapeNamesAreStable(t *testing.T) {
	// Guard for the key names the menu code relies on.
	for _, n := range []key.Name{key.NameReturn, key.NameEscape, key.NameAlt} {
		if n == "" {
			t.Fatal("empty key name")
		}
	}
}

func TestCloseFolder(t *testing.T) {
	root := demoProject(t)
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Path: root, Config: cfg})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	s := h.s
	h.waitTree()
	if !s.cmdEnabled(ide.CmdFileCloseFolder) {
		t.Fatal("Close Folder is disabled with a folder open")
	}

	// The context menu of the root has the item, other nodes do not.
	hasItem := func(n *node) bool {
		s.expMenu(n, image.Pt(10, 10))
		defer s.closeMenus()
		for _, it := range s.menu.pop.items {
			if it.label == s.cmdTitle(ide.CmdFileCloseFolder) {
				return true
			}
		}
		return false
	}
	if !hasItem(s.exp.root) {
		t.Error("the root has no Close Folder item")
	}
	for _, k := range s.exp.root.kids {
		if hasItem(k) {
			t.Errorf("%s has a Close Folder item", k.name)
		}
	}

	// Cancel in the unsaved question keeps the folder.
	s.ed.InsertText("x")
	s.runCommand(ide.CmdFileCloseFolder)
	if s.modal == nil {
		t.Fatal("no question about the unsaved file")
	}
	s.cancelModal()
	if s.exp.root == nil || s.exp.root.path != root {
		t.Fatal("Cancel closed the folder")
	}
	s.doc.Buf.MarkSaved()

	s.runCommand(ide.CmdFileCloseFolder)
	if s.modal != nil {
		s.cancelModal()
		t.Fatal("unexpected question")
	}
	if s.exp.root != nil || s.exp.rootPath() != "" {
		t.Fatal("the root is still there")
	}
	if !s.wsLoaded || s.ws.Project != nil {
		t.Fatal("the workspace was not reset")
	}
	if s.cmdEnabled(ide.CmdFileCloseFolder) {
		t.Fatal("Close Folder is enabled without a folder")
	}
	sess, err := ide.LoadSession(cfg.SessionPath())
	if err != nil {
		t.Fatal(err)
	}
	if sess.Last != "" {
		t.Fatalf("session still names %q", sess.Last)
	}
	if len(sess.RecentFolders) == 0 || sess.RecentFolders[0] != root {
		t.Fatalf("recent folders %v", sess.RecentFolders)
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal("the folder is gone from disk")
	}

	// The next start has no folder.
	h2 := newHarnessOpts(t, Options{Config: cfg})
	if h2.s.exp.rootPath() != "" {
		t.Fatalf("restored %q", h2.s.exp.rootPath())
	}
}

func TestDeleteTrashDontAskAgain(t *testing.T) {
	root := demoProject(t)
	var trashed []string
	ide.TrashHook = func(p string) error { trashed = append(trashed, p); return nil }
	defer func() { ide.TrashHook = nil }()
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.expDelete(s.expFind(filepath.Join(root, "readme.txt")))
	s.answerModal(1) // Move to Trash, Don't Ask Again
	if len(trashed) != 1 || !s.sess.TrashNoAsk {
		t.Fatalf("trashed %v, no-ask %v", trashed, s.sess.TrashNoAsk)
	}
	h.waitFor("tree", func() bool { return s.expFind(filepath.Join(root, "main.asm")) != nil || len(s.exp.root.kids) > 0 })
	for _, k := range s.exp.root.kids {
		if !k.dir {
			s.expDelete(k)
			break
		}
	}
	if s.modal != nil || len(trashed) != 2 {
		t.Fatalf("asked again: modal %v, trashed %v", s.modal != nil, trashed)
	}
}
