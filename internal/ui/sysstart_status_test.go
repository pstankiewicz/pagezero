package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// A machine code program without a BASIC SYS line is started by PageZero or
// the status says what the user has to do, in both languages.
func TestSysStartStatusTexts(t *testing.T) {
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
			{ide.Status{Kind: ide.KindRunning, SysStarted: true, SysStart: 0xC000}, "$C000"},
			{ide.Status{Kind: ide.KindRunning, SysStarted: true, SysStart: 0xC000}, "SYS 49152"},
			{ide.Status{Kind: ide.KindRunning, NoStart: true, SysStart: 0xC000}, "SYS 49152"},
			{ide.Status{Kind: ide.KindRunning, NoStart: true}, "basicupstart"},
		} {
			got := s.describe(c.st)
			if !strings.Contains(got, c.want) || strings.Contains(got, "status_") || strings.Contains(got, "{{") {
				t.Errorf("%s %+v: %q", tag, c.st, got)
			}
		}
	}
}
