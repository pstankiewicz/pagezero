package ui

import (
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// panelFocusedRig opens two problems (lines 1 and 3) and puts the keyboard in
// the Problems panel on row 2.
func panelFocusedRig(t *testing.T) *harness {
	h := assistHarness(t, "10 poke 1024,300\n20 print\n30 poke 1025,400\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 1 })
	h.s.panel.visible, h.s.panel.focusReq = true, true
	h.frame()
	h.frame()
	if !h.router.Source().Focused(&h.s.panel) {
		t.Fatal("panel not focused")
	}
	h.press(key.NameDownArrow, 0)
	if h.s.probs.Selected() < 0 {
		t.Fatal("no row selected")
	}
	if h.s.probs.Selected() == 0 {
		h.press(key.NameDownArrow, 0)
	}
	return h
}

// Ctrl+. in the Problems panel offers the fixes of the selected row (B32-B1),
// and the keyboard returns to the panel when the menu closes (B32-B2).
func TestPanelQuickFixUsesSelectedRowAndKeepsFocus(t *testing.T) {
	h := panelFocusedRig(t)
	if p, _ := h.s.probs.Current(); p.Line != 3 {
		t.Fatalf("selected row is line %d", p.Line)
	}
	h.press(".", key.ModShortcut)
	pop := h.s.menu.pop
	if pop == nil || len(pop.items) == 0 || pop.items[0].label != "Use 144 (the low byte)" {
		t.Fatalf("menu %+v", pop)
	}
	for _, it := range pop.items {
		if strings.Contains(it.label, "300") {
			t.Fatalf("fix of line 1 offered: %q", it.label)
		}
	}
	before := string(h.s.doc.Buf.Bytes())
	h.press(key.NameEscape, 0)
	if h.s.menu.pop != nil {
		t.Fatal("menu still open")
	}
	h.frame()
	if !h.router.Source().Focused(&h.s.panel) {
		t.Fatal("focus did not return to the panel")
	}
	h.press(key.NameReturn, 0)
	if got := string(h.s.doc.Buf.Bytes()); got != before {
		t.Fatalf("Enter changed the document: %q", got)
	}
}

// After the last toast closes, the keyboard goes back to the panel (B32-P3).
func TestToastCloseReturnsFocusToPanel(t *testing.T) {
	h := panelFocusedRig(t)
	h.s.notify(notice{text: "hello"})
	h.frame()
	h.s.focusToasts()
	h.frame()
	h.frame()
	if h.router.Source().Focused(&h.s.panel) {
		t.Fatal("toasts did not take the keyboard")
	}
	for i := 0; i < 10 && len(h.s.toasts.list) > 0; i++ {
		h.press(key.NameEscape, 0)
	}
	if len(h.s.toasts.list) != 0 {
		t.Fatal("toasts did not close")
	}
	h.frame()
	if !h.router.Source().Focused(&h.s.panel) {
		t.Fatal("focus did not return to the panel")
	}
	before := h.s.probs.Selected()
	h.press(key.NameUpArrow, 0)
	if h.s.probs.Selected() == before {
		t.Fatal("Up did not move the panel selection")
	}
}

// The message box and the Amend toggle are stops of the Git panel ring
// (B32-P1, B32-P2): Tab and Shift+Tab leave the box, Escape goes back to the
// list and keeps the text, Space on Amend toggles it.
func TestGitMessageBoxRingAndAmend(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	gp := &h.s.gp
	src := h.router.Source()
	h.frame()
	h.frame()
	if !src.Focused(&gp.tag) {
		t.Fatal("list not focused")
	}
	h.press(key.NameTab, 0)
	if !src.Focused(&gp.msg) {
		t.Fatal("Tab from the list did not reach the message box")
	}
	gp.msg.SetText("draft")
	h.press(key.NameEscape, 0)
	if !src.Focused(&gp.tag) || gp.msg.Text() != "draft" {
		t.Fatalf("Escape: list focused %v text %q", src.Focused(&gp.tag), gp.msg.Text())
	}
	h.press(key.NameTab, 0)
	h.press(key.NameTab, 0)
	if !src.Focused(&gp.amendTag) {
		t.Fatal("Tab from the message box did not reach Amend")
	}
	h.press(key.NameSpace, 0)
	if !gp.amend {
		t.Fatal("Space did not toggle Amend")
	}
	h.press(key.NameTab, key.ModShift)
	if !src.Focused(&gp.msg) {
		t.Fatal("Shift+Tab from Amend did not reach the message box")
	}
	h.press(key.NameTab, key.ModShift)
	if !src.Focused(&gp.tag) {
		t.Fatal("Shift+Tab from the message box did not reach the list")
	}
	h.press(key.NameTab, key.ModShift)
	if !src.Focused(&gp.amendTag) {
		t.Fatal("Shift+Tab from the list did not reach Amend")
	}
	h.press(key.NameTab, 0)
	if !src.Focused(&gp.tag) {
		t.Fatal("Tab from Amend did not reach the list")
	}
	if gp.msg.Text() != "draft" {
		t.Fatalf("text %q", gp.msg.Text())
	}
}

func TestGitToggleAmendCommand(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	h.showGit(cfg, root)
	if h.s.gp.amend {
		t.Fatal("amend on at start")
	}
	h.s.disp.Do(ide.CmdGitToggleAmend)
	if !h.s.gp.amend {
		t.Fatal("command did not turn amend on")
	}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		if h.s.cmdTitle(ide.CmdGitToggleAmend) == "" || strings.HasPrefix(h.s.cmdTitle(ide.CmdGitToggleAmend), "cmd_") {
			t.Errorf("%s: no title", lang)
		}
	}
}

// B32-P4: in the Polish UI an English title counts only as a word-start
// match, never as loose letters.
func TestPalettePolishNoLooseEnglishMatches(t *testing.T) {
	h := newHarness(t, "", nil)
	h.s.runCommand(ide.CmdViewLanguagePl)
	h.frame()
	h.s.pal.cmdsReady = false
	rows := palRowsOf(h, "run")
	for _, r := range rows {
		if r.title == "Szukanie: wyrażenie regularne" || strings.HasPrefix(r.title, "Pomoc: procedury") {
			t.Errorf("loose English match listed: %q (%d)", r.title, r.score)
		}
		if r.score < 0 {
			t.Errorf("negative score row %q (%d)", r.title, r.score)
		}
	}
	if len(rows) == 0 {
		t.Fatal(`">run" finds nothing`)
	}
	rows = palRowsOf(h, "build")
	if len(rows) == 0 || rows[0].title != "Zbuduj" {
		var ts []string
		for _, r := range rows {
			ts = append(ts, r.title)
		}
		t.Fatalf(`">build" first row, rows: %q`, ts)
	}
}
