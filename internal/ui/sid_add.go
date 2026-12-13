package ui

import (
	"bytes"

	"pagezero/internal/music"
)

// sidTunePath is the file the SID panel is about: the selected tune of the
// HVSC list on its tab, else the tune of the player.
func (s *state) sidTunePath() string {
	u := &s.sid
	if u.tab == sidTabHVSC {
		if h := &u.hv; h.ix != nil && h.sel >= 0 && h.sel < len(h.results) {
			if p, err := h.ix.FilePath(h.results[h.sel]); err == nil {
				return p
			}
		}
	}
	if u.sess != nil && u.sess.Tune() != nil {
		return u.sess.Path()
	}
	return ""
}

// sidAddToProject copies the tune of the SID panel into the project (music/,
// a name that is not taken yet), lists it in the project file and writes the
// include and the player code at the caret of the shown file.
func (s *state) sidAddToProject() {
	from := s.sidTunePath()
	if from == "" {
		s.status = s.tr.T("sid_add_none")
		return
	}
	s.sidAddPath(from)
}

// sidAddPath is sidAddToProject for the tune file at from.
func (s *state) sidAddPath(from string) {
	say := func(msg string) { s.status = msg }
	if s.ws.Project == nil || s.ws.Implicit {
		say(s.tr.T("music_no_project"))
		return
	}
	if s.cur == nil || s.cur.doc.Path == "" {
		say(s.tr.T("sid_add_no_doc"))
		return
	}
	if _, ok := s.musicDialect(); !ok {
		say(s.tr.T("music_no_dialect"))
		return
	}
	rel := s.sidProjectCopy(from)
	if rel == "" {
		rel = s.musicAddPath(from)
	}
	if rel == "" {
		say(s.mus.note)
		return
	}
	s.musicLoad(true)
	for i, t := range s.mus.tunes {
		if t.m.File == rel {
			s.mus.sel = i
		}
	}
	s.musicInsertParts(true, true)
	if s.cur != nil {
		s.show(s.cur) // the user sees the inserted text
	}
	say(s.mus.note)
}

// sidProjectCopy returns the project path of a tune of the project that has
// the very contents of the file, so that adding a tune twice reuses it.
func (s *state) sidProjectCopy(from string) string {
	p := s.ws.Project
	if p == nil {
		return ""
	}
	src, err := readCapped(from, music.MaxFile)
	if err != nil {
		return ""
	}
	for _, e := range p.Music {
		abs, err := p.Resolve(e.File)
		if err != nil {
			continue
		}
		if have, err := readCapped(abs, music.MaxFile); err == nil && bytes.Equal(have, src) {
			return e.File
		}
	}
	return ""
}
