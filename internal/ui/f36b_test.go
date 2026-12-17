package ui

import (
	"errors"
	"gioui.org/io/semantic"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"

	"pagezero/internal/ultimate"
)

// Ultimate errors reach the user in plain words in both languages, never as
// the raw Go text (B20-P1).
func TestUltimateErrorsPlainWords(t *testing.T) {
	_, perr := ultimate.ParseAddress("10.0.0.1:99999")
	_, nerr := ultimate.ParseAddress("8.8.8.8")
	_, aerr := ultimate.ParseAddress("a b")
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}
	cases := []struct {
		name string
		err  error
		key  string
	}{
		{"refused", ultimate.TransportErrForTest(refused), "ultimate_err_refused"},
		{"timeout", ultimate.ErrTimeout, "ultimate_err_timeout"},
		{"host", ultimate.TransportErrForTest(&net.DNSError{Err: "no such host", Name: "x.invalid"}), "ultimate_err_no_host"},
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
