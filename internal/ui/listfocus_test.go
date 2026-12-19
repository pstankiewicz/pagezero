package ui

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// dropFocus takes the keyboard from whatever has it.
func (h *harness) dropFocus() {
	h.router.Source().Execute(key.FocusCmd{})
	h.frame()
	h.frame()
}

// checkListFocus opens a list panel with the keys, then without, and checks
// the focus edge and the selection colour of the shared helper.
func checkListFocus(t *testing.T, h *harness, name string, ch *listChrome) {
	t.Helper()
	h.frame()
	h.frame()
	if !ch.focused {
		t.Fatalf("%s: the panel does not have the keyboard after it opened", name)
	}
	on := ch.sel
	if on != tok().Editor.Selection {
		t.Errorf("%s: focused selection %v, want the theme's %v", name, on, tok().Editor.Selection)
	}
	h.dropFocus()
	if ch.focused {
		t.Fatalf("%s: still focused after the keyboard went away", name)
	}
	if ch.sel == on || ch.sel != listSelection(tok(), false) {
		t.Errorf("%s: unfocused selection %v is not the dimmed one", name, ch.sel)
	}
}

func TestBookmarkListShowsFocus(t *testing.T) {
	h := bmProject(t, "en")
	h.atLine(2)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.s.runCommand(ide.CmdViewBookmarks)
	checkListFocus(t, h, "bookmarks", &h.s.bm.chrome)
}

func TestHistoryListShowsFocus(t *testing.T) {
	h := lhProject(t, "en")
	h.lhSave("one\n")
	h.lhSave("two\n")
	h.s.runCommand(ide.CmdFileLocalHistory)
	h.waitFor("history", func() bool { return len(h.s.lh.p.vers) > 0 })
	checkListFocus(t, h, "history", &h.s.lh.p.chrome)
}

func TestReferencesListShowsFocus(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	h.at("shared")
	h.s.langReferences()
	h.waitFor("the references", func() bool { h.frame(); return h.s.refs.visible })
	h.s.refs.focusReq = true
	checkListFocus(t, h, "references", &h.s.refs.chrome)
}

// The dimmed selection stays visible: it differs from the background.
func TestDimmedSelectionDiffersFromBackground(t *testing.T) {
	th := tok()
	if listSelection(th, false) == th.Editor.Background {
		t.Error("the unfocused selection vanished")
	}
}

// spyRows returns the row descriptions (buttons) of the semantic tree of a
// frame.
func spyRows(h *harness) []sem {
	h.frame()
	var rows []sem
	for _, n := range h.semNodes() {
		if n.Desc.Class == roleButton {
			rows = append(rows, sem{role: roleButton, label: n.Desc.Label, selected: n.Desc.Selected})
		}
	}
	return rows
}

// checkRows wants a node for every label in want (the explorer's rows are in
// the frame too), and the selected one to be the first of them.
func checkRows(t *testing.T, name string, rows []sem, want []string) {
	t.Helper()
	have := map[string]sem{}
	for _, r := range rows {
		have[r.label] = r
	}
	for i, w := range want {
		r, ok := have[w]
		switch {
		case !ok:
			t.Errorf("%s: no row %q in %+v", name, w, rows)
		case r.selected != (i == 0):
			t.Errorf("%s: row %q selected=%v", name, w, r.selected)
		}
	}
}

// Every row of the list panels is a button node named by its text, and the
// current row is selected.
func TestListRowsHaveSemantics(t *testing.T) {
	h := bmProject(t, "en")
	h.atLine(2)
	h.s.runCommand(ide.CmdEditNameBookmark)
	h.s.gfx.ask.submit("loop top")
	h.s.gfx.ask = nil
	h.atLine(3)
	h.s.runCommand(ide.CmdEditToggleBookmark)
	h.s.runCommand(ide.CmdViewBookmarks)
	h.frame()
	checkRows(t, "bookmarks", spyRows(h), []string{"main.asm:2, loop top", "main.asm:3, jmp start"})

	h2 := lhProject(t, "en")
	h2.lhSave("one\n")
	h2.lhSave("two\n")
	h2.s.runCommand(ide.CmdFileLocalHistory)
	h2.waitFor("history", func() bool { return len(h2.s.lh.p.vers) > 0 })
	checkRows(t, "history", spyRows(h2), h2.histLabels())

	h3 := navProject(t)
	h3.waitSymbols()
	h3.at("shared")
	h3.s.langReferences()
	h3.waitFor("the references", func() bool { h3.frame(); return h3.s.refs.visible })
	checkRows(t, "references", spyRows(h3), []string{"3, jsr shared", "1, util\tjsr shared", "3, shared\trts"})
}

// histLabels are the row texts of the history list, the selected one first.
func (h *harness) histLabels() []string {
	h.t.Helper()
	var out []string
	s := h.s
	now := time.Now()
	for i, v := range s.lh.p.vers {
		txt := s.histAgo(v.Time, now) + "  " + v.Time.Format("2006-01-02 15:04") + "  " + s.histActionName(v.Action) + "  " + histSize(int64(v.Size))
		if i == s.lh.p.sel {
			out = append([]string{txt}, out...)
		} else {
			out = append(out, txt)
		}
	}
	return out
}
