package ui

import (
	"path/filepath"

	"pagezero/internal/i18n"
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
	old := s.tr
	// The debug status is made of several messages that the reword cannot
	// take apart again; it is described anew in the new language.
	dst := s.ctl.Status().Debug
	wasDebug := dst.Active && s.status == s.describeDebug(dst)
	s.tr = tr
	s.initMenu()
	// Texts worded when they were made are worded again in the new language
	// (a text that is not one of ours, such as a tool's output, stays).
	rw := func(p *string) { *p = old.Reword(*p, tr) }
	rw(&s.status)
	if wasDebug {
		s.status = s.describeDebug(dst)
	}
	if m := s.modal; m != nil {
		rw(&m.title)
		rw(&m.msg)
		for i := range m.btns {
			rw(&m.btns[i].label)
		}
	}
	for p := s.menu.pop; p != nil; p = p.child {
		for i := range p.items {
			rw(&p.items[i].label)
		}
	}
	if a := s.gfx.ask; a != nil {
		rw(&a.label)
		for i := range a.buttons {
			rw(&a.buttons[i].label)
		}
	}
	if d := s.gfx.imp; d != nil {
		rw(&d.note)
	}
	rw(&s.mus.note)
	rw(&s.mus.prompt.label)
	rw(&s.mus.sfx.problem)
	rw(&s.mm.note)
	rw(&s.sid.note)
	if s.dbg != nil {
		rw(&s.dbg.note)
		rw(&s.dbg.prompt.label)
	}
	for _, t := range s.gfx.tabs {
		msg := old.Reword(t.ed.Status(), tr)
		t.ed.SetTranslator(tr)
		t.ed.SetStatus(msg)
	}
	for _, od := range s.docs {
		if od.cmpSrc != nil {
			od.title = tr.TF("git_head_title", map[string]any{"Name": filepath.Base(od.cmpSrc.doc.Path)})
		}
	}
	s.pal.cmdsReady = false
	if s.pal.open {
		s.refilter()
	}
	s.wake()
}

// setUILanguage switches the interface language at once and, when save is
// set, writes it to "[ui] language" in the settings file.
func (s *state) setUILanguage(tag string, save bool) {
	tr, err := i18n.New(tag)
	if err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": s.osErrText(err)})
		return
	}
	s.applyLanguage(tr)
	if !save || s.cfg == nil {
		return // without a config folder nothing is written (tests)
	}
	path := s.cfg.SettingsPath()
	old := s.tr
	s.saveSetting(func(x *settings.Settings) { x.UI.Language = tag },
		func() error { return settings.SetUILanguage(path, tag) },
		func() { s.applyLanguage(old) },
		func(error) { s.langSig = s.settingsSig() }) // our own write is not an edit by hand
}

// languageRecheck follows an edit of "[ui] language" and "[ui] theme" in the
// settings file made while the app runs (it is called when the window gets
// the focus). The -lang option wins over the file's language.
func (s *state) languageRecheck() {
	if s.cfg == nil {
		return
	}
	sig := s.settingsSig()
	if sig == s.langSig {
		return
	}
	s.langSig = sig
	// The file changed by hand: read it off the UI thread, replace the
	// settings snapshot, and apply what the UI follows.
	path := s.cfg.SettingsPath()
	s.bg(func() func() {
		set, _, err := settings.Load(path)
		if err != nil {
			return func() {}
		}
		return func() {
			s.snapshotSet(set)
			s.applyFileSettings(set)
		}
	})
}

// applyFileSettings applies the language, theme and motion of settings read
// from the file after an edit by hand.
func (s *state) applyFileSettings(set settings.Settings) {
	s.applyTheme(set.UI.Theme, false) // "[ui] theme" edited by hand
	s.applyMotion(set.UI.Motion(), false)
	if s.langPinned {
		return
	}
	tr, err := i18n.New(i18n.Choose("", set.UI.Language))
	if err != nil || tr.Language() == s.tr.Language() {
		return
	}
	s.applyLanguage(tr)
}
