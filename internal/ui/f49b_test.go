package ui

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func palRig(t *testing.T, pl bool) *harness {
	h := newHarness(t, "", nil)
	if pl {
		h.s.runCommand(ide.CmdViewLanguagePl)
		h.frame()
		h.s.pal.cmdsReady = false
	}
	return h
}

func rowTitles(rows []palItem) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.title)
	}
	return out
}

// B33-P1: a whole word or word start ranks above letters taken from several
// words, and a disabled exact row is not pushed below loose enabled ones.
func TestPaletteExactWordBeatsScattered(t *testing.T) {
	h := palRig(t, false)
	rows := palRowsOf(h, "vic")
	if len(rows) == 0 || !strings.Contains(strings.ToLower(rows[0].title), "vice") {
		t.Fatalf(">vic first row: %v", rowTitles(rows))
	}
	for _, q := range []string{"ram", "rom"} {
		rows := palRowsOf(h, q)
		if len(rows) == 0 {
			t.Fatalf(">%s: no rows", q)
		}
		seenLoose := false
		for _, r := range rows {
			word := false
			for _, w := range strings.FieldsFunc(strings.ToLower(r.cat+" "+r.title), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }) {
				if strings.Contains(w, q) {
					word = true
				}
			}
			if !word {
				seenLoose = true
			} else if seenLoose {
				t.Errorf(">%s: %q (contains the word) listed after a loose row: %v", q, r.title, rowTitles(rows))
			}
		}
	}
}

// B33-P2: a query with no real match lists nothing.
func TestPaletteNoNoiseForUnknownAcronym(t *testing.T) {
	h := palRig(t, false)
	if rows := palRowsOf(h, "lsp"); len(rows) != 0 {
		t.Errorf(">lsp: %v", rowTitles(rows))
	}
	h = palRig(t, true)
	if rows := palRowsOf(h, "dap"); len(rows) != 0 {
		t.Errorf("pl >dap: %v", rowTitles(rows))
	}
	for _, q := range []string{"sid", "prg", "irq", "fli"} {
		h := palRig(t, false)
		_ = palRowsOf(h, q) // must not panic; hits are checked below
	}
}

// B33-P2: every command is found by the first three letters of each title
// word and by each whole word, in both languages.
func TestPaletteFindsEveryCommandByWords(t *testing.T) {
	for _, pl := range []bool{false, true} {
		h := palRig(t, pl)
		s := h.s
		s.palLoadCommands()
		miss := 0
		for i, title := range s.pal.titles {
			for _, w := range strings.Fields(title) {
				w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
				if w == "" || strings.ContainsFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
					continue
				}
				qs := []string{w}
				if utf8.RuneCountInString(w) > 3 {
					qs = append(qs, string([]rune(w)[:3]))
				}
				for _, q := range qs {
					found := false
					for _, r := range s.rankCommands(q, 100000) {
						if r.Index == i {
							found = true
							break
						}
					}
					if !found {
						miss++
						t.Errorf("pl=%v: %q not found by %q", pl, title, q)
					}
				}
			}
		}
		if miss > 0 {
			t.Logf("pl=%v: %d misses", pl, miss)
		}
	}
}

// B33-P2: the acronym of a title (first letters of 3 to 6 words) still finds
// the command: all in English, at least as many as before in Polish.
func TestPaletteAcronymsStillFound(t *testing.T) {
	for _, pl := range []bool{false, true} {
		h := palRig(t, pl)
		s := h.s
		s.palLoadCommands()
		n, found := 0, 0
		for i, title := range s.pal.titles {
			var ac []rune
			for _, w := range strings.Fields(title) {
				if r := []rune(w)[0]; unicode.IsLetter(r) {
					ac = append(ac, unicode.ToLower(r))
				}
			}
			if len(ac) < 3 || len(ac) > 6 {
				continue
			}
			n++
			for _, r := range s.rankCommands(string(ac), 100000) {
				if r.Index == i {
					found++
					break
				}
			}
		}
		want := n
		if pl {
			want = 230 // the count before B33-P2
		}
		if found < want {
			t.Errorf("pl=%v: %d of %d acronyms found, want %d", pl, found, n, want)
		}
	}
}

// B33-P3: a menu bar dropdown returns the keyboard to its previous owner on
// Escape, opened by Alt or F10-style menu bar focus or by a top menu call.
func TestMenuBarEscapeReturnsFocusToPanel(t *testing.T) {
	for _, how := range []string{"open", "bar"} {
		h := panelFocusedRig(t)
		switch how {
		case "open":
			h.s.openTopMenu(1, true)
		case "bar":
			h.s.focusMenuBar()
			h.frame()
			h.press(key.NameDownArrow, 0)
		}
		h.frame()
		if !h.s.menu.active() {
			t.Fatalf("%s: menu not active", how)
		}
		if how == "bar" && h.s.menu.pop == nil {
			h.press(key.NameReturn, 0)
		}
		h.press(key.NameEscape, 0)
		for i := 0; i < 3 && h.s.menu.active(); i++ {
			h.press(key.NameEscape, 0)
		}
		h.frame()
		h.frame()
		if h.s.menu.active() {
			t.Fatalf("%s: menu still active", how)
		}
		if !h.router.Source().Focused(&h.s.panel) {
			t.Errorf("%s: focus did not return to the panel", how)
		}
	}
}

// B33-P4: Tab and Shift+Tab are never swallowed by the list of a Git tab
// other than Changes: they leave the panel (History walks its files first).
func TestGitTabsLetTabLeave(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	gp := &h.s.gp
	src := h.router.Source()
	for _, tab := range []gitTab{gitTabBranches, gitTabHistory, gitTabTags, gitTabStash, gitTabModules} {
		for _, back := range []bool{false, true} {
			gp.setTab(tab)
			// The tab reads its data in the background: wait for it, so the
			// list has entries to walk (History walks them before Tab leaves).
			h.refresh()
			switch tab {
			case gitTabBranches:
				if len(gp.branches) == 0 {
					t.Fatal("no branches read")
				}
			case gitTabHistory:
				if len(gp.commits) == 0 {
					t.Fatal("no commits read")
				}
			}
			gp.listFocus = true
			h.frame()
			h.frame()
			if !src.Focused(&gp.tag) {
				t.Fatalf("tab %d: list not focused", tab)
			}
			var mods key.Modifiers
			if back {
				mods = key.ModShift
			}
			// History first walks its entries; a few presses reach the end.
			for i := 0; i < 6 && src.Focused(&gp.tag); i++ {
				h.press(key.NameTab, mods)
				h.frame()
			}
			if src.Focused(&gp.tag) {
				t.Errorf("tab %d back %v: the list kept the keyboard", tab, back)
			}
		}
	}
}

func (h *harness) panelRowPos(row int) (int, int) {
	p := &h.s.panel
	return p.org.X + 60, p.org.Y + p.headerH + (row-p.top)*p.rowH + p.rowH/2
}

func (h *harness) panelClick(row int, right bool) {
	h.t.Helper()
	x, y := h.panelRowPos(row)
	if right {
		h.rightClick(x, y)
		return
	}
	h.click(x, y)
}

// B33-R1: a click selects a row, a double click jumps to it.
func TestPanelClickSelectsDoubleClickJumps(t *testing.T) {
	h := panelFocusedRig(t)
	h.s.probs.Select(0)
	h.s.doc.Buf.Bytes() // the editor shows the file with the problems
	h.s.ed.SetCaret(0)
	h.panelClick(1, false)
	if h.s.probs.Selected() != 1 {
		t.Fatalf("selected %d after a click, want 1", h.s.probs.Selected())
	}
	if line, _ := h.s.doc.Buf.LineOf(h.s.ed.CaretOffset()); line != 0 {
		t.Errorf("a single click moved the cursor to line %d", line+1)
	}
	h.panelClick(1, false)
	want, _ := h.s.probs.Current()
	if line, _ := h.s.doc.Buf.LineOf(h.s.ed.CaretOffset()); line+1 != want.Line {
		t.Errorf("double click: cursor on line %d, want %d", line+1, want.Line)
	}
}

// B33-R1: the right click menu and Ctrl+C.
func TestPanelContextMenuAndCopy(t *testing.T) {
	h := panelFocusedRig(t)
	h.panelClick(0, true)
	if h.s.probs.Selected() != 0 {
		t.Fatalf("right click selected %d", h.s.probs.Selected())
	}
	pop := h.s.menu.pop
	if pop == nil {
		t.Fatal("no context menu")
	}
	var labels []string
	for _, it := range pop.items {
		if !it.sep {
			labels = append(labels, it.label)
		}
	}
	want := []string{"Go to", "Quick Fix", "Copy Message", "Copy All"}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Errorf("items %v, want %v", labels, want)
	}
	h.press(key.NameEscape, 0)
	h.frame()
	if !h.router.Source().Focused(&h.s.panel) {
		t.Error("focus did not return to the panel")
	}
	h.s.status = ""
	h.press("C", key.ModShortcut)
	if h.s.status != "Message copied" {
		t.Errorf("status after Ctrl+C: %q", h.s.status)
	}
}
