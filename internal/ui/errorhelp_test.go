package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/settings"
)

// errorHelpRig is a BASIC project with a user settings file.
func errorHelpRig(t *testing.T) *harness {
	t.Helper()
	h := packRig(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         "10 i=15\n20 a(i)=1\n30 end\n",
		"src/main.asm":  "rts\n",
	})
	h.waitFor("the file", func() bool { return h.s.doc != nil && h.s.doc.Name() != "" })
	return h
}

func TestRuntimeErrorOpensHelpByDefault(t *testing.T) {
	h := errorHelpRig(t)
	if !h.s.userSettings().Debug.ErrorHelp {
		t.Fatal("error_help is not on by default")
	}
	h.s.openPath(filepath.Join(h.s.ws.Project.Root, "a.bas"))
	h.s.runtimePoll(badSubscript(1))
	if !h.s.help.visible {
		t.Fatal("help did not open on a run time error")
	}
}

func TestRuntimeErrorHelpCanBeTurnedOff(t *testing.T) {
	h := errorHelpRig(t)
	s := h.s
	s.runCommand("settings.open")
	h.settleSettings()
	row := -1
	for i, r := range s.setd.rows {
		if r.kind == setErrHelp {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("no row for the setting in the dialog")
	}
	if got := s.settingsValue(s.setd.rows[row]); got != "on" {
		t.Fatalf("value %q, want on", got)
	}
	s.settingsToggle(row)
	h.settleSettings()
	if set := s.userSettings(); set.Debug.ErrorHelp {
		t.Fatal("toggle did not write error_help = false")
	}
	if got := s.settingsValue(s.setd.rows[row]); got != "off" {
		t.Fatalf("value %q, want off", got)
	}
	s.closeSettings()

	s.openPath(filepath.Join(s.ws.Project.Root, "a.bas"))
	s.help.visible = false
	s.runtimePoll(badSubscript(1))
	if s.help.visible {
		t.Fatal("help opened although it is turned off")
	}
	// The error is still marked at its line and named in the status.
	if s.status == "" || s.ed == nil {
		t.Fatalf("status %q", s.status)
	}
	if line, _ := s.doc.Buf.LineOf(s.ed.CaretOffset()); line != 1 {
		t.Fatalf("caret on line %d, want the error line", line)
	}

	// And on again.
	s.runCommand("settings.open")
	h.settleSettings()
	s.settingsToggle(row)
	h.settleSettings()
	if !s.userSettings().Debug.ErrorHelp {
		t.Fatal("toggle did not turn it on")
	}
	s.help.visible = false
	s.runtimePoll(badSubscript(2))
	if !s.help.visible {
		t.Fatal("help did not open again")
	}
}

func TestErrorHelpSettingKeepsOtherLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := settings.SetDebugErrorHelp(path, false); err != nil {
		t.Fatal(err)
	}
	set, _, err := settings.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if set.Debug.ErrorHelp {
		t.Fatal("false not read back")
	}
	set, _, err = settings.Load(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil || !set.Debug.ErrorHelp {
		t.Fatalf("default: %v %v", set.Debug.ErrorHelp, err)
	}
}
