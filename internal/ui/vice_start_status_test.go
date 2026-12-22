package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/vice"
)

// Audit 52, A52-P2, A52-P3: start-up failures of VICE and a lost monitor
// connection read as sentences in both languages, not as raw Go errors.
func TestVICEStartStatusTexts(t *testing.T) {
	raw := errors.New("vice: starting the emulator: binmon: connecting to 127.0.0.1:1: context deadline exceeded")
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
			{ide.Status{Kind: ide.KindCrashed, Err: &vice.StartError{Kind: vice.StartTimeout, Timeout: 1500 * time.Millisecond, Err: raw}}, "2 s"},
			{ide.Status{Kind: ide.KindCrashed, Err: &vice.StartError{Kind: vice.StartExited, Detail: "cannot open ROM", Err: raw}}, "cannot open ROM"},
			{ide.Status{Kind: ide.KindCrashed, Err: &vice.StartError{Kind: vice.StartNotRun, Detail: "permission denied", Err: fmt.Errorf("vice: start x: %w", fs.ErrPermission)}}, "VICE"},
			{ide.Status{Kind: ide.KindCrashed, Err: &vice.StartError{Kind: vice.StartPortTaken, Err: raw}}, "VICE"},
			{ide.Status{Kind: ide.KindCrashed, Err: fmt.Errorf("x: %w", vice.ErrAlreadyRunning)}, ""},
			{ide.Status{Kind: ide.KindCrashed, Err: &vice.StartError{Kind: vice.StartOther, Err: errors.New("vice: odd failure")}}, "vice: odd failure"},
			{ide.Status{Kind: ide.KindError, Err: ide.ErrVICEMonitorLost}, "VICE"},
		} {
			got := s.describe(c.st)
			if !strings.Contains(got, c.want) || strings.Contains(got, "binmon") || (c.want != "vice: odd failure" && strings.Contains(got, "vice:")) ||
				strings.Contains(got, "status_") || strings.Contains(got, "already running") || strings.Contains(got, "was lost; VICE") {
				t.Errorf("%s %+v: %q", tag, c.st, got)
			}
		}
	}
}
