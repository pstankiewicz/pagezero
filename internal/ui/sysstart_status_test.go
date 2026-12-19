package ui

import (
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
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
			{ide.Status{Kind: ide.KindRunning, NoStart: true}, "SYS <"},
		} {
			got := s.describe(c.st)
			if !strings.Contains(got, c.want) || strings.Contains(got, "status_") || strings.Contains(got, "{{") {
				t.Errorf("%s %+v: %q", tag, c.st, got)
			}
		}
	}
}

// A debug run that was started with SYS says so once, in both languages, and
// still says what the debugger is doing.
func TestDebugStatusMentionsSysStart(t *testing.T) {
	for tag, want := range map[string]string{"en": "Started at $C000 (SYS 49152)", "pl": "Uruchomiono od $C000 (SYS 49152)"} {
		tr, err := i18n.New(tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		dbg := ide.DebugStatus{Active: true, State: debugger.Running}
		got := s.describe(ide.Status{Kind: ide.KindRunning, Debug: dbg, SysStarted: true, SysStart: 0xC000})
		if !strings.Contains(got, want) || !strings.Contains(got, tr.T("status_debug_running")) || strings.Count(got, "SYS") != 1 {
			t.Errorf("%s: %q", tag, got)
		}
		if plain := s.describe(ide.Status{Kind: ide.KindRunning, Debug: dbg}); strings.Contains(plain, "SYS") {
			t.Errorf("%s: no SYS start, but %q", tag, plain)
		}
	}
}

// The merged problem of a missing start address is worded in Polish, with the
// assistant's text, not the assembler's English line.
func TestNoStartProblemIsPolish(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr, probs: problems.New()}
	s.probs.Set([]problems.Problem{{File: "a.asm", Line: 1, Col: 1, Severity: toolchain.Error, Tool: "zpasm", Message: "No start address: add `*= $c000`"}})
	s.probs.SetExtra([]problems.Problem{{File: "a.asm", Line: 1, Col: 1, Severity: toolchain.Warning, Tool: "assist", Key: "mc_no_origin", Message: "no start address"}})
	if s.probs.Len() != 1 || s.probs.Errors != 1 {
		t.Fatalf("%d problems, %d errors", s.probs.Len(), s.probs.Errors)
	}
	got := s.problemMessage(s.probs.At(0))
	if !strings.Contains(got, "brak adresu startowego") || strings.Contains(got, "No start address") {
		t.Errorf("message %q", got)
	}
}

// With no assistant entry (the editor has not looked at the file) the
// assembler's English error is still worded in Polish.
func TestNoStartProblemIsPolishWithoutAssistant(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr, probs: problems.New()}
	s.probs.Set([]problems.Problem{{File: "a.asm", Line: 1, Col: 1, Severity: toolchain.Error, Tool: "zpasm", Message: "No start address: add `*= $c000`"}})
	if s.probs.Len() != 1 || s.probs.Errors != 1 {
		t.Fatalf("%d problems, %d errors", s.probs.Len(), s.probs.Errors)
	}
	got := s.problemMessage(s.probs.At(0))
	if !strings.Contains(got, "brak adresu startowego") || strings.Contains(got, "No start address") {
		t.Errorf("message %q", got)
	}
}
