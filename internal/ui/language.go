package ui

import (
	"path/filepath"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// langIs reports whether the interface language has this base tag.
func (s *state) langIs(base string) bool {
	b, _ := s.tr.Language().Base()
	return b.String() == base
}

// applyLanguage swaps the translator and rebuilds what caches texts (the menu
// bar, the open command palette). Everything else asks s.tr on each frame.
func (s *state) applyLanguage(tr *i18n.Localizer) {
	s.tr = tr
	s.initMenu()
	// Texts worded when they were made: drop them or word them again.
	s.status = ""
	s.modal = nil
	s.menu.pop = nil
	s.gfx.ask = nil
	s.mus.prompt.active = false
	if s.dbg != nil {
		s.dbg.prompt.active = false
	}
	for _, t := range s.gfx.tabs {
		t.ed.SetTranslator(tr)
	}
	for _, od := range s.docs {
		if od.cmpSrc != nil {
			od.title = tr.TF("git_head_title", map[string]any{"Name": filepath.Base(od.cmpSrc.doc.Path)})
		}
	}
	if s.pal.open && !s.pal.files {
		s.pal.titles = s.pal.titles[:0]
		for _, c := range ide.AllCommands {
			s.pal.titles = append(s.pal.titles, s.cmdTitle(c))
		}
		s.refilter()
	}
	s.wake()
}

// setUILanguage switches the interface language at once and, when save is
// set, writes it to "[ui] language" in the settings file.
func (s *state) setUILanguage(tag string, save bool) {
	tr, err := i18n.New(tag)
	if err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": err})
		return
	}
	s.applyLanguage(tr)
	if !save || s.cfg == nil {
		return // without a config folder nothing is written (tests)
	}
	if err := settings.SetUILanguage(s.cfg.SettingsPath(), tag); err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": err})
	}
	s.langSig = s.settingsSig()
}

// languageRecheck follows an edit of "[ui] language" in the settings file
// made while the app runs (it is called when the window gets the focus). The
// -lang option wins over the file, so then nothing changes.
func (s *state) languageRecheck() {
	if s.cfg == nil || s.langPinned {
		return
	}
	sig := s.settingsSig()
	if sig == s.langSig {
		return
	}
	s.langSig = sig
	set, _, err := settings.Load(s.cfg.SettingsPath())
	if err != nil {
		return
	}
	tr, err := i18n.New(i18n.Choose("", set.UI.Language))
	if err != nil || tr.Language() == s.tr.Language() {
		return
	}
	s.applyLanguage(tr)
}
