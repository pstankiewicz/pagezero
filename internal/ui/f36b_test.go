package ui

import (
	"context"
	"errors"
	"fmt"
	"gioui.org/io/semantic"
	"image"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"pagezero/internal/secret"
	"pagezero/internal/ultimate"
)

// Ultimate errors reach the user in plain words in both languages, never as
// the raw Go text (B20-P1).
func TestUltimateErrorsPlainWords(t *testing.T) {
	_, perr := ultimate.ParseAddress("10.0.0.1:99999")
	_, nerr := ultimate.ParseAddress("8.8.8.8")
	_, aerr := ultimate.ParseAddress("a b")
	// A real refused connection: a local port nobody listens on. Another
	// test can grab the freed port, so retry with a fresh port; the case
	// below is deterministic either way.
	var refused error
	for i := 0; i < 20 && !errors.Is(refused, ultimate.ErrRefused); i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		ln.Close()
		c, err := ultimate.New(ultimate.Config{Host: addr, Timeout: 2 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		_, refused = c.Version(context.Background())
	}
	if !errors.Is(refused, ultimate.ErrRefused) {
		t.Logf("no real refused dial after 20 tries (last: %v); using a constructed error", refused)
		refused = fmt.Errorf("%w (dial tcp 127.0.0.1:1: connection refused)", ultimate.ErrRefused)
	}
	cases := []struct {
		name string
		err  error
		key  string
	}{
		{"refused", refused, "ultimate_err_refused"},
		{"timeout", ultimate.ErrTimeout, "ultimate_err_timeout"},
		{"host", fmt.Errorf("%w (lookup x.invalid)", ultimate.ErrNoHost), "ultimate_err_no_host"},
		{"password", ultimate.ErrUnauth, "ultimate_err_password"},
		{"port", perr, "ultimate_err_bad_port"},
		{"not local", nerr, "ultimate_err_not_local"},
		{"bad address", aerr, "ultimate_err_bad_address"},
		{"other", errors.New("dial tcp 1.2.3.4: weird"), "ultimate_err_other"},
	}
	for _, lang := range []string{"en", "pl"} {
		h := langHarness(t, lang)
		for _, c := range cases {
			got := h.s.ultimateErr(c.err)
			if want := h.s.tr.T(c.key); got != want {
				t.Errorf("%s %s: got %q, want %q", lang, c.name, got, want)
			}
			if strings.Contains(got, "dial tcp") || strings.Contains(got, "ultimate:") || strings.Contains(got, c.key) {
				t.Errorf("%s %s: raw text %q", lang, c.name, got)
			}
		}
	}
}

// A toast is drawn above the dialogs and their scrim, and a real click on its
// button works: the action closes the dialog first (B20-B1).
func TestToastClickWithDialogOpen(t *testing.T) {
	for _, dlg := range []string{"none", "examples", "tools", "settings"} {
		h := langHarness(t, "en")
		s := h.s
		switch dlg {
		case "examples":
			s.openExamples()
		case "tools":
			s.openTools("")
		case "settings":
			s.openSettings()
		}
		h.frame()
		s.notify(notice{kind: toastError, key: "build", text: "No address is set.", acts: []toastAct{s.openSettingsAct(setUltHost)}})
		h.frame()
		h.frame()
		h.clickSem(semantic.Button, s.tr.T("toast_open_settings"))
		if !s.setd.open || s.setd.rows[s.setd.sel].kind != setUltHost {
			t.Errorf("%s: Settings not open at the address row", dlg)
		}
		if s.xt.open || s.exw.open {
			t.Errorf("%s: another dialog stayed open", dlg)
		}
	}
}

// The password row shows one dot per typed character (at most 32) only while
// it is edited; a saved password shows the same words whatever its length
// (B20-N3).
func TestPasswordMaskLength(t *testing.T) {
	h := ultRig(t, &secret.Fake{})
	s := h.s
	s.settingsSelect(settingsRowOfNoT(s, setUltPassword))
	s.settingsToggle(s.setd.sel)
	s.settingsEditType(strings.Repeat("x", 50))
	row := s.setd.rows[s.setd.sel]
	if v := s.settingsValue(row); strings.Count(v, "•") != 32 || strings.Contains(v, "x") {
		t.Errorf("value %q", v)
	}
	s.settingsEditCancel()
	if v := s.settingsValue(row); strings.Contains(v, "•") {
		t.Errorf("value after the edit %q", v)
	}
}

// The hint under the Settings rows wraps whole at 420 px (B20-N1).
func TestSettingsHintWrapsAt420(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := langHarness(t, lang)
		s := h.s
		h.size = image.Pt(420, 760)
		s.openSettings()
		h.frame()
		var clipped []string
		textClipSpy = func(x string) { clipped = append(clipped, x) }
		h.frame()
		textClipSpy = nil
		hint := s.tr.T("settings_change_hint")
		for _, c := range clipped {
			if strings.HasPrefix(hint, c) || strings.HasPrefix(c, strings.Fields(hint)[0]) {
				t.Errorf("%s: hint cut: %q", lang, c)
			}
		}
		if dir := os.Getenv("PZ_SHOTS"); dir != "" {
			h.shot(t, dir, "f36b-settings-420-"+lang+".png")
		}
	}
}
