package ui

import (
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
)

func topItems(t *testing.T, s *state, title string) []menuItem {
	t.Helper()
	for _, top := range s.menu.tops {
		if top.title == title {
			return top.items()
		}
	}
	t.Fatalf("no %q menu", title)
	return nil
}

func subOf(t *testing.T, s *state, items []menuItem, label string) []menuItem {
	t.Helper()
	for _, it := range items {
		if it.label == label && it.sub != nil {
			return it.sub()
		}
	}
	t.Fatalf("no %q submenu", label)
	return nil
}

func menuHasCmd(items []menuItem, c ide.Command) bool {
	for _, it := range items {
		if it.cmd == c {
			return true
		}
	}
	return false
}

// V60A-R6: the languages are one submenu, the focus-only commands another;
// the View menu itself keeps neither.
func TestViewMenuLanguageAndFocusSubmenus(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	view := topItems(t, s, s.tr.T("menu_view"))
	for _, c := range []ide.Command{ide.CmdViewLanguageEn, ide.CmdViewLanguagePl, ide.CmdFocusDock, ide.CmdFocusEditor, ide.CmdNotifyFocus, ide.CmdNotifyDismiss} {
		if menuHasCmd(view, c) {
			t.Errorf("%s is still a row of the View menu", c)
		}
	}
	lang := subOf(t, s, view, s.tr.T("menu_view_language"))
	if !menuHasCmd(lang, ide.CmdViewLanguageEn) || !menuHasCmd(lang, ide.CmdViewLanguagePl) {
		t.Errorf("Language submenu: %+v", lang)
	}
	if got := s.itemTitle(menuItem{cmd: ide.CmdViewLanguagePl}); got != "Polski" {
		t.Errorf("language row %q", got)
	}
	if got := s.cmdTitle(ide.CmdViewLanguagePl); got != "Language: Polski" {
		t.Errorf("the palette title changed: %q", got)
	}
	focus := subOf(t, s, view, s.tr.T("menu_view_focus"))
	for _, c := range []ide.Command{ide.CmdFocusDock, ide.CmdFocusEditor, ide.CmdNotifyFocus, ide.CmdNotifyDismiss} {
		if !menuHasCmd(focus, c) {
			t.Errorf("Focus submenu lacks %s", c)
		}
	}
	grp := subOf(t, s, focus, s.tr.T("menu_focus_group"))
	if !menuHasCmd(grp, ide.CmdViewGroup1) || !menuHasCmd(grp, ide.CmdViewGroup4) {
		t.Errorf("Focus Editor Group submenu: %+v", grp)
	}
}

// V60A-R7: Panels and Options stay enabled without a debug session, and a
// panel opens with its "needs a session" state; the stepping rows stay off.
func TestDebugMenuPanelsAndOptionsEnabledIdle(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	dbg := topItems(t, s, s.tr.T("menu_debug"))
	for _, key := range []string{"menu_debug_panels", "menu_debug_options"} {
		var found bool
		for _, it := range dbg {
			if it.label == s.tr.T(key) {
				found = true
				if !s.enabledItem(it) {
					t.Errorf("%s is disabled without a session", key)
				}
			}
		}
		if !found {
			t.Errorf("no %s row", key)
		}
	}
	for _, c := range []ide.Command{ide.CmdStepOver, ide.CmdPause, ide.CmdStopOnBRK} {
		if en, why := s.cmdState(c); en || why == "" {
			t.Errorf("%s: enabled=%v reason=%q", c, en, why)
		}
	}
	if s.dbg != nil {
		t.Fatal("a dock without a session")
	}
	s.disp.Do(ide.CmdPanelMemory)
	if s.dbg == nil || s.dbg.hidden || s.dbg.tab != tabMemory || !s.dbg.retained {
		t.Fatalf("the Memory panel did not open idle: %+v", s.dbg)
	}
	h.frame()
	h.frame()
	if s.dbg == nil {
		t.Fatal("the idle dock was dropped by the next frame")
	}
	s.disp.Do(ide.CmdToggleDebugDock)
	if !s.dbg.hidden {
		t.Error("the idle dock cannot be hidden")
	}
}

// V60A-R5: Apply Changes has its own icon, not a rotate arrow like Restart,
// and the dock toggle at the right end says what it does and its key.
func TestDebugBarApplyIconAndDockTip(t *testing.T) {
	r := newDriveRig(t, "en")
	r.startDebugging()
	r.stopComputer(2)
	apply, ok := barItem(r.s, "applyChanges")
	if !ok {
		t.Fatal("no Apply Changes button")
	}
	restart, _ := barItem(r.s, "restart")
	if apply.icon != icons.Zap || apply.icon == restart.icon {
		t.Errorf("Apply Changes icon %v, Restart %v", apply.icon, restart.icon)
	}
	dock := r.s.dockItem()
	tip := r.s.debugBarTip(dock)
	if !strings.Contains(tip, r.s.tr.T("dbgbar_panels_tip")) || !strings.Contains(tip, r.s.shortcut(ide.CmdToggleDebugDock)) {
		t.Errorf("dock tooltip %q", tip)
	}
}
