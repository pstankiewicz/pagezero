package ui

import (
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/settings"
)

func TestRaiseOnStopOnlyForBreakpointLikeStops(t *testing.T) {
	h := errorHelpRig(t)
	s := h.s
	if !s.userSettings().Debug.RaiseOnStop {
		t.Fatal("raise_on_stop is not on by default")
	}
	raised := 0
	s.raiseWindow = func() { raised++ }
	for _, r := range []debugger.Reason{debugger.ReasonBreakpoint, debugger.ReasonWatchpoint, debugger.ReasonBRK, debugger.ReasonBasicError} {
		s.raiseForStop(&debugger.Stop{Reason: r})
	}
	if raised != 4 {
		t.Fatalf("raised %d times for 4 breakpoint-like stops", raised)
	}
	for _, r := range []debugger.Reason{debugger.ReasonStep, debugger.ReasonPause, debugger.ReasonRunTo, debugger.ReasonStart} {
		s.raiseForStop(&debugger.Stop{Reason: r})
	}
	if raised != 4 {
		t.Fatalf("a step, pause or start stop raised the window (%d)", raised)
	}
}

func TestRaiseOnStopCanBeTurnedOff(t *testing.T) {
	h := errorHelpRig(t)
	s := h.s
	s.runCommand("settings.open")
	h.settleSettings()
	row := -1
	for i, r := range s.setd.rows {
		if r.kind == setRaise {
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
	if s.userSettings().Debug.RaiseOnStop {
		t.Fatal("toggle did not write raise_on_stop = false")
	}
	s.closeSettings()
	raised := 0
	s.raiseWindow = func() { raised++ }
	s.raiseForStop(&debugger.Stop{Reason: debugger.ReasonBreakpoint})
	if raised != 0 {
		t.Fatal("the window was raised with the setting off")
	}
}

func TestRaiseOnStopSettingKeepsOtherLines(t *testing.T) {
	path := t.TempDir() + "/settings.toml"
	if err := settings.SetDebugRaiseOnStop(path, false); err != nil {
		t.Fatal(err)
	}
	set, _, err := settings.Load(path)
	if err != nil || set.Debug.RaiseOnStop {
		t.Fatalf("written false: %v %v", set.Debug.RaiseOnStop, err)
	}
}
