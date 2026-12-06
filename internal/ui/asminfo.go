package ui

import (
	"pagezero/internal/editor/view"
	"pagezero/internal/gutter"
	"pagezero/internal/settings"
)

// The assembler info columns of the gutter (address, cycles, bytes).
//
// The data comes from gutter.Service, which assembles the unsaved buffers
// with zpasm in a worker goroutine. Nothing here runs the assembler or waits
// for it: a frame compares a few version numbers, may arm the debounce timer
// (a mutex and a timer reset) and, once the timer fired, copies the modified
// assembler buffers for a job. No timer runs while nothing is edited.

// isAsm reports whether a document is assembler source.
func isAsm(od *openDoc) bool { return od != nil && od.doc.Lang.ID == "asm" }

// infoEligible reports whether the info columns are shown for a document: the
// setting is on, it is assembler and it lies in the project (zpasm needs the
// project-relative name to resolve includes).
func (s *state) infoEligible(od *openDoc) bool {
	return s.asmInfo && isAsm(od) && s.relPath(od) != ""
}

// infoFor returns the view's Info function of a document.
func (s *state) infoFor(od *openDoc) func(line int) view.InfoCell {
	return func(line int) view.InfoCell {
		rel := s.relPath(od)
		sn := s.gut.Latest()
		c := sn.Cell(rel, line)
		if !c.OK && !sn.Has(rel) {
			// Not assembled by zpasm (ca65, KickAssembler, DASM): cycles from the text.
			return s.cyclesCell(od, line)
		}
		return view.InfoCell{OK: c.OK, Addr: c.Addr, Bytes: c.Bytes, Cycles: c.Cycles, Plus: c.Plus}
	}
}

// setAsmInfo shows or hides the columns; save writes the choice to the
// settings file.
func (s *state) setAsmInfo(on, save bool) {
	s.asmInfo = on
	if !on {
		s.gut.Clear()
		s.gutDoc = ""
	} else {
		s.gut.Touch()
	}
	if !save || s.cfg == nil {
		return
	}
	if err := settings.SetEditorAsmInfo(s.cfg.SettingsPath(), on); err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": err})
	}
}

// gutterFrame runs once per frame, before the layout.
func (s *state) gutterFrame() {
	// Switch the columns on the views of the shown tabs.
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == nil || t.ed == nil {
				continue
			}
			if want := s.inlayEligible(t.od); want != (t.ed.Inlay != nil) {
				if want {
					t.ed.Inlay = s.inlayFor(t.od)
				} else {
					t.ed.Inlay = nil
				}
			}
			if want := s.infoEligible(t.od); want != (t.ed.Info != nil) {
				if want {
					t.ed.Info = s.infoFor(t.od)
				} else {
					t.ed.Info = nil
				}
			}
		}
	}
	if !s.asmInfo || s.cur == nil {
		return
	}

	// Anything that can change the numbers: the project, and the text and
	// language of the assembler buffers.
	ver := uint64(0)
	for _, od := range s.docs {
		if isAsm(od) {
			ver += od.doc.Buf.Version() + 1<<32
		}
	}
	if s.gutProj != s.ws.Project {
		s.gutProj = s.ws.Project
		s.gut.Clear()
		s.gutDoc = ""
		ver++
	}
	rel := ""
	if s.infoEligible(s.cur) {
		rel = s.relPath(s.cur)
	}
	if ver != s.gutVer {
		s.gutVer = ver
		if rel != "" {
			s.gut.Touch()
		}
	}
	// A file the snapshot does not cover (another tab got the focus) needs
	// its own assembly.
	if rel != "" && rel != s.gutDoc && !s.gut.Latest().Has(rel) {
		s.gutDoc = rel
		s.gut.Touch()
	}
	if rel != "" && s.gut.Due() {
		s.gutDoc = rel
		buf, big := s.gutBuffers()
		s.gut.Start(gutter.Job{Project: s.ws.Project, Doc: rel, Buffers: buf, TooBig: big})
	}
}

// gutBuffers copies the unsaved assembler buffers of the project: they stand
// in for the files on disk. The copy happens only when a job starts, which is
// after the keys stopped for the debounce time.
func (s *state) gutBuffers() (m map[string]string, tooBig bool) {
	total := 0
	for _, od := range s.docs {
		if !isAsm(od) || !od.doc.Buf.Modified() {
			continue
		}
		rel := s.relPath(od)
		if rel == "" {
			continue
		}
		if total += od.doc.Buf.Len(); total > gutter.MaxSourceBytes {
			return nil, true
		}
		if m == nil {
			m = map[string]string{}
		}
		m[rel] = string(od.doc.Buf.Bytes())
	}
	return m, false
}
