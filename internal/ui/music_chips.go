package ui

import (
	"errors"
	"fmt"
	"image/color"
	"strings"

	"pagezero/internal/music"
	"pagezero/internal/project"
	"pagezero/internal/vice"
)

// The SID chips VICE gets besides the one at $D400: the project's sid_chips
// and the extra chips of its tunes. The Tunes tab shows them in a row and V
// (Music > Set SID Chips for VICE) edits the project's list in a prompt.

// formatChips writes addresses as "$D420 $D440".
func formatChips(chips []uint16) string {
	parts := make([]string, len(chips))
	for i, a := range chips {
		parts[i] = fmt.Sprintf("$%04X", a)
	}
	return strings.Join(parts, " ")
}

// chipErrText is the sentence for a *music.ChipError, "" for other errors.
func (s *state) chipErrText(err error) string {
	var ce *music.ChipError
	if !errors.As(err, &ce) {
		return ""
	}
	if ce.Many {
		return s.tr.TF("sid_chips_many", map[string]any{"Count": ce.Count, "Max": ce.Max})
	}
	return s.tr.TF("sid_chips_addr", map[string]any{"Addr": fmt.Sprintf("%04X", ce.Addr), "Tune": ce.Tune})
}

// musicChipsRow is the text and colour of the row in the Tunes tab.
func (s *state) musicChipsRow() (string, color.NRGBA) {
	p := s.ws.Project
	if p == nil || s.ws.Implicit {
		return "", tok().TextSecondary
	}
	var infos []*music.Info
	for _, t := range s.mus.tunes {
		if t.info != nil {
			infos = append(infos, t.info)
		}
	}
	chips, err := music.ExtraChips(p.SIDChipAddrs(), infos)
	if err != nil {
		return s.chipErrText(err), tok().Error
	}
	if len(chips) == 0 {
		return s.tr.T("music_chips_none"), tok().TextSecondary
	}
	return s.tr.TF("music_chips_line", map[string]any{"List": formatChips(chips)}), tok().TextSecondary
}

// musicSIDChips asks for the project's list of extra SID chips.
func (s *state) musicSIDChips() {
	p := s.ws.Project
	if p == nil || s.ws.Implicit {
		s.mus.note = s.tr.T("music_no_project")
		return
	}
	pr := &s.mus.prompt
	pr.active, pr.label, pr.focus = true, s.tr.T("music_prompt_chips"), true
	pr.commit = s.musicSetChips
	pr.ed.SetText(formatChips(p.SIDChipAddrs()))
}

// musicSetChips checks what the user typed against what VICE takes and writes
// it to pagezero.toml as sid_chips.
func (s *state) musicSetChips(text string) {
	m := &s.mus
	p := s.ws.Project
	if p == nil {
		return
	}
	chips, err := project.ParseSIDChips(text)
	var bad *project.BadSIDChip
	if errors.As(err, &bad) {
		m.note = s.tr.TF("music_chips_bad", map[string]any{"Token": bad.Token})
		return
	}
	for i, a := range chips {
		if !vice.ValidSIDAddress(a) {
			m.note = s.chipErrText(&music.ChipError{Addr: a, Tune: "sid_chips"})
			return
		}
		for _, o := range chips[:i] {
			if o == a {
				m.note = s.tr.TF("music_chips_dup", map[string]any{"Addr": fmt.Sprintf("%04X", a)})
				return
			}
		}
	}
	if len(chips) > vice.MaxExtraSIDs {
		m.note = s.chipErrText(&music.ChipError{Many: true, Count: len(chips), Max: vice.MaxExtraSIDs})
		return
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		m.note = msg
		return
	}
	if err := project.SetSIDChips(p.Root, chips); err != nil {
		m.note = s.tr.TF("music_chips_write_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	s.tomlEdited()
	s.reloadProject()
	if len(chips) == 0 {
		m.note = s.tr.T("music_chips_cleared")
		return
	}
	m.note = s.tr.TF("music_chips_set", map[string]any{"List": formatChips(chips)})
}
