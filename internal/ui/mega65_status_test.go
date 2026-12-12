package ui

import (
	"errors"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// The status of a MEGA65 run speaks of xmega65 and the MEGA65 ROM, in
// both languages, and never of VICE or x16emu.
func TestMEGA65StatusTexts(t *testing.T) {
	for _, tag := range []string{"en", "pl"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, c := range []struct {
			st   ide.Status
			want string
		}{
			{ide.Status{Kind: ide.KindLaunching, MEGA65: true}, "xmega65"},
			{ide.Status{Kind: ide.KindRunning, MEGA65: true}, "xmega65"},
			{ide.Status{Kind: ide.KindExited, MEGA65: true}, "xmega65"},
			{ide.Status{Kind: ide.KindCrashed, MEGA65: true, Err: errors.New("boom")}, "boom"},
			{ide.Status{Kind: ide.KindNoVice, MEGA65: true, SettingsKey: "vice.mega65"}, "vice.mega65"},
			{ide.Status{Kind: ide.KindNoDialect, MEGA65: true, SettingsKey: "images.mega65_rom", DialectName: "MEGA65 ROM"}, "MEGA65.ROM"},
			{ide.Status{Kind: ide.KindC64Only, MEGA65: true, C64Only: ide.C64OnlyMEGA65Net, MachineName: "MEGA65"}, "Debug"},
			{ide.Status{Kind: ide.KindRunning, MEGA65: true, MEGA65Onboarding: true}, "RETURN"},
			{ide.Status{Kind: ide.KindError, MEGA65: true, Err: ide.ErrMEGA65MonitorLost}, "Xemu"},
			{ide.Status{Kind: ide.KindC64Only, MEGA65: true, C64Only: ide.C64OnlyOpenROMs, MachineName: "MEGA65"}, "Open-ROMs"},
			{ide.Status{Kind: ide.KindC64Only, MEGA65: true, C64Only: ide.C64OnlyNotPRG, MachineName: "MEGA65"}, "xmega65"},
		} {
			got := s.describe(c.st)
			if !strings.Contains(got, c.want) || strings.Contains(got, "x16emu") || strings.Contains(got, "VICE") || strings.Contains(got, "status_") {
				t.Errorf("%s %+v: %q", tag, c.st, got)
			}
		}
	}
}
