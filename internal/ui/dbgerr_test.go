package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// The dock shows a debugger error as a translated sentence; the raw text is
// in the tooltip, or quoted in the sentence when no sentence fits (audit 47,
// A47-P1).
func TestDbgErrSentence(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		raw := "write $C000: binmon: command 0x02: context deadline exceeded"
		s.dbgStatus = ide.DebugStatus{Err: raw, ErrKey: "dbgerr_no_answer"}
		msg := s.dbgErrSentence(s.dbgStatus)
		if msg != tr.T("dbgerr_no_answer") || strings.Contains(msg, "binmon") {
			t.Errorf("%s: %q", lang, msg)
		}
		if tip := s.dbgErrTip(msg); !strings.Contains(tip, raw) {
			t.Errorf("%s: tip %q", lang, tip)
		}
		s.dbgStatus = ide.DebugStatus{Err: "odd", ErrKey: "dbgerr_other"}
		msg = s.dbgErrSentence(s.dbgStatus)
		if !strings.Contains(msg, "odd") || msg == "odd" || s.dbgErrTip(msg) != "" {
			t.Errorf("%s: other %q", lang, msg)
		}
	}
}
