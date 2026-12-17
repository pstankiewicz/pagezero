package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/ultimate"
)

func TestUltimateMessages(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr, keymap: ide.DefaultKeymap()}
		sts := []ide.Status{
			{Kind: ide.KindSending},
			{Kind: ide.KindSent, Sent: ultimate.KindPRG},
			{Kind: ide.KindSent, Sent: ultimate.KindCRT},
			{Kind: ide.KindSent, Sent: ultimate.KindDisk},
			{Kind: ide.KindUltimateFailed, Err: errors.New("x")},
			{Kind: ide.KindTesting},
			{Kind: ide.KindTestOK, Version: "0.1"},
			{Kind: ide.KindChecking},
			{Kind: ide.KindCheckOK, Version: "0.1"},
			{Kind: ide.KindCheckOK, Version: "0.1", Password: settings.PasswordMigrated},
			{Kind: ide.KindSent, Password: settings.PasswordInFile},
			{Kind: ide.KindTestOK, PasswordWarn: true},
			{Kind: ide.KindNoUltimate, SettingsKey: "ultimate.host", SettingsPath: "/x/settings.toml"},
		}
		for _, st := range sts {
			got := s.describe(st)
			if got == "" || strings.Contains(got, "status_") || strings.Contains(got, "{{") || strings.Contains(got, "<no value>") {
				t.Errorf("%s kind %d: %q", lang, st.Kind, got)
			}
		}
		for _, e := range []error{ultimate.ErrUnauth, ultimate.ErrTimeout, ultimate.ErrTooLarge, ultimate.ErrBadFile,
			ultimate.ErrRedirected, ultimate.ErrBigAnswer, ultimate.ErrNoAddress, ultimate.ErrNoPrompt, ultimate.ErrCheckFailed, fmt.Errorf("wrapped: %w", ultimate.ErrUnauth)} {
			if got := s.ultimateErr(e); got == "" || strings.HasPrefix(got, "ultimate_err_") || strings.HasPrefix(got, "ultimate:") {
				t.Errorf("%s %v: %q", lang, e, got)
			}
		}
		for _, c := range []ide.Command{ide.CmdRunUltimate, ide.CmdTestUltimate, ide.CmdCheckUltimate} {
			if got := s.cmdTitle(c); got == "" || strings.HasPrefix(got, "cmd_") {
				t.Errorf("%s %s: %q", lang, c, got)
			}
		}
	}
}

// The messages of a missing Ultimate address, MEGA65 ROM and image name no
// config key or file, and say the next step (A17-P3).
func TestMissingSettingMessagesArePlain(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, st := range []ide.Status{
			{Kind: ide.KindNoUltimate, SettingsKey: "ultimate.host", SettingsPath: "/x/settings.toml"},
			{Kind: ide.KindNoDialect, MEGA65: true, SettingsKey: "images.mega65_rom", SettingsPath: "/x/settings.toml"},
			{Kind: ide.KindNoDialect, SettingsKey: "dialects.simons", SettingsPath: "/x/settings.toml", DialectName: "X"},
		} {
			got := s.describe(st)
			for _, bad := range []string{"ultimate.host", "images.", "dialects.", "/x/", "settings.toml", "{{"} {
				if strings.Contains(got, bad) {
					t.Errorf("%s %d: %q shows %q", lang, st.Kind, got, bad)
				}
			}
			if !strings.Contains(got, tr.T("tools_window_ref")) && st.Kind != ide.KindNoUltimate {
				t.Errorf("%s %d: %q gives no way to the Tools window", lang, st.Kind, got)
			}
		}
	}
	// The Ultimate message comes with a toast that opens Settings.
	h := quietHarness(t)
	st := ide.Status{Kind: ide.KindNoUltimate}
	h.s.status = h.s.describe(st)
	h.s.buildToast(st)
	l := h.s.toasts.list
	if len(l) != 1 || len(l[0].acts) != 1 || l[0].acts[0].label != h.s.tr.T("toast_open_settings") {
		t.Fatalf("toasts %+v", l)
	}
	l[0].acts[0].act()
	if !h.s.setd.open {
		t.Fatal("the toast button did not open Settings")
	}
}
