package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"pagezero/internal/ide"
)

// winPos is the window position of a point in a panel whose offset in the
// column is yOff (the inverse of stackAt for a pointer event).
func (h *harness) winPos(yOff int, p image.Point) image.Point { return h.s.stackAt(yOff, p) }

func (h *harness) rightClickAt(p image.Point) { h.rightClick(p.X, p.Y) }

func (h *harness) popLabels() []string {
	var out []string
	if h.s.menu.pop == nil {
		return nil
	}
	for _, it := range h.s.menu.pop.items {
		l := it.label
		if l == "" && it.cmd != "" {
			l = h.s.cmdTitle(it.cmd)
		}
		out = append(out, l)
	}
	return out
}

func (h *harness) moveTo(p image.Point) {
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
	h.frame()
	h.frame()
}

// U58-P4: a Problems row under the pointer is highlighted.
func TestProblemsRowHover(t *testing.T) {
	h := panelFocusedRig(t)
	x, y := h.panelRowPos(1)
	h.moveTo(image.Pt(x, y))
	if h.s.panel.hoverRow != 2 {
		t.Fatalf("hoverRow %d, want 2", h.s.panel.hoverRow)
	}
	h.moveTo(image.Pt(x, h.s.panel.org.Y-10))
	h.router.Queue(pointer.Event{Kind: pointer.Leave, Source: pointer.Mouse})
	h.frame()
	if h.s.panel.hoverRow != 0 {
		t.Fatalf("hoverRow %d after leaving", h.s.panel.hoverRow)
	}
}

func bmPanelRig(t *testing.T) *harness {
	h := bmProject(t, "en")
	h.atLine(2)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.atLine(3)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.s.runCommand(ide.CmdViewBookmarks)
	h.frame()
	h.frame()
	return h
}

// The Bookmarks rows show hover and a right click selects the row and opens
// the menu (Go to, Rename, Remove).
func TestBookmarksHoverAndContextMenu(t *testing.T) {
	h := bmPanelRig(t)
	p := &h.s.bm
	if len(p.list) != 2 {
		t.Fatalf("%d bookmarks", len(p.list))
	}
	at := image.Pt(60, p.headerH+p.rowH+p.rowH/2) // the second row
	h.moveTo(h.winPos(p.yOff, at))
	if p.hover != 2 {
		t.Fatalf("hover %d, want 2", p.hover)
	}
	h.rightClickAt(h.winPos(p.yOff, at))
	if p.sel != 1 {
		t.Fatalf("right click selected %d", p.sel)
	}
	got := strings.Join(h.popLabels(), "|")
	if h.s.menu.pop == nil || len(h.s.menu.pop.items) != 3 || strings.Contains(got, "bm_") {
		t.Fatalf("menu %q", got)
	}
}

func TestReferencesContextMenu(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	h.at("shared")
	h.s.langReferences()
	h.waitFor("the references", func() bool { h.frame(); return h.s.refs.visible })
	h.frame()
	r := &h.s.refs
	row := -1
	for i, rw := range r.rows {
		if rw.item >= 0 {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("no use row")
	}
	at := image.Pt(60, r.headerH+(row-r.top)*r.rowH+r.rowH/2)
	h.rightClickAt(h.winPos(r.yOff, at))
	if r.sel != row {
		t.Fatalf("right click selected %d, want %d", r.sel, row)
	}
	if h.s.menu.pop == nil || len(h.s.menu.pop.items) != 1 {
		t.Fatalf("menu %v", h.popLabels())
	}
	h.s.menu.pop.items[0].act()
	if r.activated != row {
		t.Errorf("Go to: activated %d, want %d", r.activated, row)
	}
}

// U58-P6, P4: a version row of the local history shows hover; a right click
// selects it and opens the menu with the panel's actions.
func TestLocalHistoryHoverAndContextMenu(t *testing.T) {
	h := lhProject(t, "en")
	h.lhSave("one\n")
	h.lhSave("two\n")
	h.s.runCommand(ide.CmdFileLocalHistory)
	h.waitFor("versions", func() bool { h.frame(); return h.s.lh.p.loaded && len(h.s.lh.p.vers) == 2 })
	h.frame()
	p := &h.s.lh.p
	at := image.Pt(40, p.headerH+p.rowH+p.rowH/2)
	h.moveTo(h.winPos(p.yOff, at))
	if p.hover != 2 {
		t.Fatalf("hover %d, want 2", p.hover)
	}
	h.rightClickAt(h.winPos(p.yOff, at))
	if p.sel != 1 {
		t.Fatalf("right click selected %d", p.sel)
	}
	if h.s.menu.pop == nil || len(h.s.menu.pop.items) != 4 {
		t.Fatalf("menu %v", h.popLabels())
	}
	for _, it := range h.s.menu.pop.items {
		if it.cmd == "" {
			t.Error("an item without a command")
		}
	}
}

// U58-P6: a right click on a Git change row selects it and opens a menu with
// the actions the row has.
func TestGitChangeRowContextMenu(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	if err := os.WriteFile(filepath.Join(root, "new.asm"), []byte("rts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.frame()
	h.frame()
	gp := &s.gp
	row := -1
	for i, r := range gp.rows {
		if !r.header && r.group == ggUntracked {
			row = i
		}
	}
	if row < 0 {
		t.Fatalf("no untracked row in %+v", gp.rows)
	}
	at := rowZoneAt(t, s, row) // the zones are the list rows in order
	h.rightClickAt(h.winPos(gp.yOff, at))
	if gp.sel != row {
		t.Fatalf("right click selected %d, want %d", gp.sel, row)
	}
	got := strings.Join(h.popLabels(), "|")
	if got != "Stage|Open diff|Open file|Discard…" {
		t.Fatalf("menu %q", got)
	}
}

// The Problems panel's close X is a kit button: the probe sees it by its
// name, and a click closes the panel.
func TestProblemsCloseIsKitButton(t *testing.T) {
	h := panelFocusedRig(t)
	p := newBtnProbe()
	h.s.probe = p
	t.Cleanup(func() { h.s.probe = nil })
	h.frame()
	found := false
	for _, name := range p.drawn {
		if name == h.s.tr.T("btn_close") {
			found = true
		}
	}
	if !found {
		t.Fatal("no close button drawn in the Problems panel")
	}
	pn := &h.s.panel
	h.s.probe = nil
	h.click(pn.org.X+pn.closeX+pn.headerH/2, pn.org.Y+pn.headerH/2)
	if pn.visible {
		t.Fatal("a click on the X did not close the panel")
	}
}
