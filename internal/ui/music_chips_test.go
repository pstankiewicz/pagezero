package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/music"
)

// V opens a prompt with the project's list; what is typed is checked against
// what VICE takes and goes to pagezero.toml as sid_chips.
func TestSIDChipsAreSetFromThePanel(t *testing.T) {
	h := musicRig(t, nil)
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	h.press("V", 0)
	pr := &h.s.mus.prompt
	if !pr.active || pr.label == "" || pr.commit == nil {
		t.Fatalf("no prompt: %+v", pr)
	}
	pr.commit("$D420, 0xde00")
	root := h.s.ws.Project.Root
	if got := h.s.ws.Project.SIDChipAddrs(); !slices.Equal(got, []uint16{0xD420, 0xDE00}) {
		t.Fatalf("%x (note %q)", got, h.s.mus.note)
	}
	text, _ := os.ReadFile(filepath.Join(root, "pagezero.toml"))
	if !strings.Contains(string(text), "sid_chips = [0xD420, 0xDE00]\n") {
		t.Errorf("%s", text)
	}
	// The SID tab of the debug dock reads these chips as well.
	if got := h.s.musicChips(); !slices.Equal(got, []uint16{0xD400, 0xD420, 0xDE00}) {
		t.Errorf("%x", got)
	}
	// The row of the panel says so.
	if txt, _ := h.s.musicChipsRow(); !strings.Contains(txt, "$D420") || !strings.Contains(txt, "$DE00") {
		t.Errorf("%q", txt)
	}
	// The prompt starts with the list there is.
	h.s.musicSIDChips()
	if got := h.s.mus.prompt.ed.Text(); got != "$D420 $DE00" {
		t.Errorf("%q", got)
	}
	// Empty clears it.
	h.s.mus.prompt.active = false
	h.s.musicSetChips("  ")
	if got := h.s.ws.Project.SIDChipAddrs(); len(got) != 0 {
		t.Errorf("%x", got)
	}
	text, _ = os.ReadFile(filepath.Join(root, "pagezero.toml"))
	if strings.Contains(string(text), "sid_chips") {
		t.Errorf("%s", text)
	}
}

// Refusals are worded in both languages and write nothing.
func TestSIDChipsRefusalsAreLocalized(t *testing.T) {
	for lang, want := range map[string][]string{
		"en": {"VICE cannot place a SID chip at $D430", "is not an address", "at most 3", "listed twice"},
		"pl": {"VICE nie może umieścić układu SID pod $D430", "nie jest adresem", "najwyżej 3", "wymieniony dwa razy"},
	} {
		h := musicRig(t, nil)
		tr, _ := i18n.New(lang)
		h.s.tr = tr
		h.s.toggleMusic(musicTabTunes)
		before, _ := os.ReadFile(filepath.Join(h.s.ws.Project.Root, "pagezero.toml"))
		for i, in := range []string{"$D430", "zz", "$D420 $D440 $D460 $D480", "$D420 $D420"} {
			h.s.mus.note = ""
			h.s.musicSetChips(in)
			if !strings.Contains(h.s.mus.note, want[i]) {
				t.Errorf("%s %q: %q does not say %q", lang, in, h.s.mus.note, want[i])
			}
		}
		after, _ := os.ReadFile(filepath.Join(h.s.ws.Project.Root, "pagezero.toml"))
		if string(before) != string(after) {
			t.Errorf("%s: the project file changed", lang)
		}
	}
}

// The status line of a run that is not started for the SID chips.
func TestSIDChipsStatusIsLocalized(t *testing.T) {
	h := musicRig(t, nil)
	st := ide.Status{Kind: ide.KindBadSIDChips, Err: &music.ChipError{Many: true, Count: 4, Max: 3}}
	if got := h.s.describe(st); !strings.Contains(got, "Not started") || !strings.Contains(got, "at most 3") {
		t.Errorf("%q", got)
	}
	tr, _ := i18n.New("pl")
	h.s.tr = tr
	if got := h.s.describe(st); !strings.Contains(got, "Nie uruchomiono") || !strings.Contains(got, "najwyżej 3") {
		t.Errorf("%q", got)
	}
}
