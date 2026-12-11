package ui

import (
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// TestMessagesShowTheKeyOfTheCommand checks that the messages that name a
// key show the one of the active keymap, in both languages.
func TestMessagesShowTheKeyOfTheCommand(t *testing.T) {
	cases := []struct {
		id  string
		cmd ide.Command
	}{
		{"status_measure_no_session", ide.CmdDebug},
		{"status_profile_no_session", ide.CmdDebug},
		{"status_vic_no_session", ide.CmdDebug},
		{"status_ultimate_sent", ide.CmdStop},
		{"dbg_snap_empty", ide.CmdSnapshotSave},
		{"dbg_snap_empty", ide.CmdSnapshotRestore},
		{"assist_help_fixes", ide.CmdQuickFix},
		{"help_panel_intro", ide.CmdHelpSymbol},
	}
	for _, lang := range []string{"en", "pl"} {
		h := memProject(t, lang, map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
		for _, c := range cases {
			got := h.s.tutKeys(h.s.tr.T(c.id))
			if strings.Contains(got, "{key:") {
				t.Errorf("%s %s: key not expanded: %q", lang, c.id, got)
			}
			if k := h.s.shortcut(c.cmd); k != "" && !strings.Contains(got, k) {
				t.Errorf("%s %s: %q lacks the key %q of %s", lang, c.id, got, k, c.cmd)
			}
		}
	}
}
