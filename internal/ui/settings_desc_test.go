package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

func settingsRowIndex(s *state, kind int) int {
	for i, r := range s.setd.rows {
		if r.kind == kind {
			return i
		}
	}
	return -1
}

// Every row has a description in both languages (audit 49, C49-P4).
func TestSettingsRowsHaveDescriptions(t *testing.T) {
	en := map[int]string{}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		s.openSettings()
		for _, r := range s.setd.rows {
			if r.kind == setHeader {
				continue
			}
			d := s.settingsDesc(r)
			if d == "" || strings.HasPrefix(d, "settings_desc_") {
				t.Errorf("%s: row %d (%s) has no description: %q", lang, r.kind, s.settingsLabel(r), d)
			}
			if lang == "en" {
				en[r.kind] = d
			} else if d == en[r.kind] {
				t.Errorf("pl: row %d description is English: %q", r.kind, d)
			}
		}
	}
}

// A VICE option says when it takes effect; a key that cannot save says why
// (audit 49, C49-P3).
func TestSettingsEmulatorNotesAndSilentReturns(t *testing.T) {
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	s := newState(Options{Tr: tr}, func() {})
	s.openSettings()
	if got := s.settingsSavedNote(setWarp); !strings.Contains(got, "VICE starts next") {
		t.Errorf("warp note %q", got)
	}
	if got := s.settingsSavedNote(setSoundDev); !strings.Contains(got, "VICE starts next") {
		t.Errorf("sound device note %q", got)
	}
	if got := s.settingsSavedNote(setWrap); got != s.tr.T("settings_saved") {
		t.Errorf("editor note %q", got)
	}
	// The reload goroutine reads s.cfg; let it finish before the test
	// swaps it (audit 59, R59-P2).
	s.pumpBg(func() bool { return s.setd.loaded && s.setd.pend == 0 })
	if !s.setd.loaded {
		t.Fatal("settings reload did not finish")
	}
	// No settings folder: the key says so.
	s.cfg = nil
	s.setd.note = ""
	s.settingsToggle(settingsRowIndex(s, setWarp))
	if !strings.Contains(s.setd.note, "settings folder") {
		t.Errorf("no folder note %q", s.setd.note)
	}
	// A folder, but the file is not read yet.
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	h.s.openSettings()
	h.s.setd.loaded, h.s.setd.note = false, ""
	h.s.settingsToggle(settingsRowIndex(h.s, setWarp))
	if !strings.Contains(h.s.setd.note, "loading") {
		t.Errorf("loading note %q", h.s.setd.note)
	}
	// Saved: the note says when it applies.
	h.s.openSettings()
	h.settleSettings()
	h.s.settingsToggle(settingsRowIndex(h.s, setWarp))
	if !strings.Contains(h.s.setd.note, "VICE") {
		t.Errorf("saved note %q", h.s.setd.note)
	}
}
