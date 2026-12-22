package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/vice/binmon"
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

// The errors of the snapshots, rewind, the profiler, coverage, the timeline,
// the VIC capture and the panel reads are sentences in the UI's language
// with a next step; the tool's text is in the tooltip, or quoted when no
// sentence fits (audit 48, A48-P1, A48-P2, A48-R2).
func TestToolErrSentence(t *testing.T) {
	deadline := fmt.Errorf("binmon: command 0x41: %w", context.DeadlineExceeded)
	long := fmt.Errorf("%w (270 bytes)", binmon.ErrFileName)
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		cases := []struct {
			err error
			key string
		}{
			{deadline, "dbgerr_no_answer"},
			{long, "toolerr_path_long"},
			{ide.ErrCoverageRunning, "toolerr_coverage_running"},
			{fmt.Errorf("x: %w", debugger.ErrNoTextMonitor), "toolerr_no_text_monitor"},
			{debugger.ErrUnsupported, "dbgerr_unsupported"},
		}
		for _, c := range cases {
			key := ide.ErrKey(c.err)
			if key != c.key {
				t.Errorf("%v: key %q, want %q", c.err, key, c.key)
			}
			msg := s.toolErrSentence(key, c.err.Error())
			if msg != tr.T(c.key) || strings.Contains(msg, "binmon") {
				t.Errorf("%s %v: %q", lang, c.err, msg)
			}
			if tip := s.toolErrTip(key, c.err.Error()); !strings.Contains(tip, c.err.Error()) {
				t.Errorf("%s %v: tip %q", lang, c.err, tip)
			}
		}
		for _, k := range []string{"toolerr_no_profiler", "toolerr_no_raster"} {
			if m := s.toolErrSentence(k, "raw"); m != tr.T(k) || m == k {
				t.Errorf("%s: %s %q", lang, k, m)
			}
		}
		// An error with no sentence is quoted, with the next step.
		odd := errors.New("binmon: VICE refused command 0x41")
		msg := s.toolErrSentence(ide.ErrKey(odd), odd.Error())
		if !strings.Contains(msg, odd.Error()) || msg == odd.Error() || s.toolErrTip(ide.ErrKey(odd), odd.Error()) != "" {
			t.Errorf("%s: other %q", lang, msg)
		}
		// The snapshot and rewind messages use them.
		if m := s.snapshotErrText(deadline); m != tr.T("dbgerr_no_answer") {
			t.Errorf("%s: snapshot %q", lang, m)
		}
		if m := s.snapshotErrText(long); m != tr.T("toolerr_path_long") {
			t.Errorf("%s: snapshot path %q", lang, m)
		}
		if m := s.rewindErrText(deadline); !strings.Contains(m, tr.T("dbgerr_no_answer")) || strings.Contains(m, "binmon") {
			t.Errorf("%s: rewind %q", lang, m)
		}
		if m := s.rewindErrText(debugger.ErrRewindTooFar); m != tr.T("status_rewind_too_far") {
			t.Errorf("%s: rewind sentinel %q", lang, m)
		}
	}
}

// A run failure is not "Cannot build"; Debug of a language that runs inside
// the emulator points to Run; an Apply Changes that stopped part way or whose
// jump failed says what is in memory (audit 48, A48-P6, A48-P7, A48-R1).
func TestRunAndApplyFailureTexts(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr, keymap: ide.DefaultKeymap()}
		build := tr.TF("status_build_error", map[string]any{"Err": ""})
		run := s.describe(ide.Status{Kind: ide.KindError, Err: &ide.RunError{Err: fmt.Errorf("starting the program: %w", context.DeadlineExceeded)}})
		if strings.HasPrefix(run, build) || !strings.Contains(run, tr.T("dbgerr_no_answer")) {
			t.Errorf("%s: run %q", lang, run)
		}
		se := s.describe(ide.Status{Kind: ide.KindError, Err: &ide.SettingsError{Path: "/cfg/settings.toml", Err: errors.New("bad toml")}})
		if strings.HasPrefix(se, build) || !strings.Contains(se, "/cfg/settings.toml") || !strings.Contains(se, "bad toml") || strings.Contains(se, "{{") {
			t.Errorf("%s: settings %q", lang, se)
		}
		nd := s.describe(ide.Status{Kind: ide.KindError, Err: &ide.NoDebugError{Name: "Simon's BASIC"}})
		if strings.HasPrefix(nd, build) || !strings.Contains(nd, "Simon's BASIC") || strings.Contains(nd, "{{") {
			t.Errorf("%s: no debug %q", lang, nd)
		}
		part := s.applyFailedText(&ide.ReloadPartialError{Done: 3, Total: 20, Err: context.DeadlineExceeded})
		if !strings.Contains(part, "3") || !strings.Contains(part, "20") || !strings.Contains(part, tr.T("dbgerr_no_answer")) || strings.Contains(part, "deadline") {
			t.Errorf("%s: partial %q", lang, part)
		}
		jump := s.applyFailedText(&ide.ReloadJumpError{Addr: 0xC000, Err: errors.New("odd")})
		if !strings.Contains(jump, "$C000") || !strings.Contains(jump, "odd") || strings.HasPrefix(jump, tr.TF("status_apply_failed", map[string]any{"Err": ""})[:10]) {
			t.Errorf("%s: jump %q", lang, jump)
		}
	}
}
