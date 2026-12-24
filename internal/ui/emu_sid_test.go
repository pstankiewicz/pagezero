package ui

import "testing"

// The SID model row: off the 6581, the toggle writes 8580 in the settings,
// the dialog shows it and a running built-in machine takes it.
func TestSettingsSIDModelRow(t *testing.T) {
	emuTestHooks(t, nil, &emuTestOut{})
	h := errorHelpRig(t)
	s := h.s
	t.Cleanup(s.emuShutdown)
	s.emuShow()
	h.waitFor("the machine", func() bool { return s.emu.sess != nil })
	s.runCommand("settings.open")
	h.settleSettings()
	row := -1
	for i, r := range s.setd.rows {
		if r.kind == setSIDModel {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("no row for the SID model")
	}
	if got := s.settingsValue(s.setd.rows[row]); got != s.tr.T("settings_sid_6581") {
		t.Fatalf("value %q", got)
	}
	s.settingsToggle(row)
	h.settleSettings()
	if !s.userSettings().Emulator.SID8580() {
		t.Fatal("the toggle did not write sid_model = 8580")
	}
	if got := s.settingsValue(s.setd.rows[row]); got != s.tr.T("settings_sid_8580") {
		t.Fatalf("value %q", got)
	}
	s.settingsToggle(row)
	h.settleSettings()
	if set := s.userSettings(); set.Emulator.SID8580() || set.Emulator.SIDModel != "6581" {
		t.Fatalf("%+v", set.Emulator)
	}
}
