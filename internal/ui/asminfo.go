package ui

import (
	"pagezero/internal/editor/view"
	"pagezero/internal/gutter"
	"pagezero/internal/settings"
	"pagezero/internal/symidx"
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

// isHighLevel reports whether a document is C or Prog8 source: its gutter
// shows the address and size of each line from the address map of the last
// build (there are no cycles to read from the text).
func isHighLevel(od *openDoc) bool {
	if od == nil {
		return false
	}
	switch symidx.LangOf(od.doc.Path) {
	case symidx.LangC, symidx.LangProg8:
		return true
	}
	return od.doc.Lang.ID == "prog8"
}

// infoColumns reports whether the view of a document has the info columns:
// assembler files (zpasm assembles them live, the other assemblers give their
// addresses after a build) and C and Prog8 files after a build.
func (s *state) infoColumns(od *openDoc) bool {
	if isBasicDoc(od) {
		return s.bc.on // the cost of each BASIC line (basiccost.go)
	}
	return s.asmInfo && (isAsm(od) || isHighLevel(od)) && s.relPath(od) != ""
}

// infoFor returns the view's Info function of a document.
func (s *state) infoFor(od *openDoc) func(line int) view.InfoCell {
	if isBasicDoc(od) {
		return func(line int) view.InfoCell { return s.basicCell(od, line) }
	}
	return func(line int) view.InfoCell {
		rel := s.relPath(od)
		if isHighLevel(od) {
			return s.buildCell(od, rel, line, view.InfoCell{})
		}
		sn := s.gut.Latest()
		c := sn.Cell(rel, line)
		if !c.OK && !sn.Has(rel) {
			// Not assembled by zpasm (ca65, KickAssembler, DASM): the cycles
			// from the text, the address from the last build.
			return s.buildCell(od, rel, line, s.cyclesCell(od, line))
		}
		return view.InfoCell{OK: c.OK, Addr: c.Addr, Bytes: c.Bytes, Cycles: c.Cycles, Plus: c.Plus}
	}
}

// buildCell adds the address and size the last build gave a line to the cell
// read from the text (base). The map belongs to the file as it was built: a
// buffer that was edited since shows no address, as the lines may have moved.
func (s *state) buildCell(od *openDoc, rel string, line int, base view.InfoCell) view.InfoCell {
	if !s.mapFresh(od, rel) {
		return base
	}
	addr, n, ok := infoCell(s.buildInfo(), rel, line)
	if !ok {
		return base
	}
	base.OK, base.NoAddr, base.Addr = true, false, addr
	if n > 0 {
		base.Bytes = n
	}
	return base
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
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.AsmInfo = on }, func() error { return settings.SetEditorAsmInfo(path, on) },
		func() { s.setAsmInfo(!on, false) }, nil)
}

// gutterFrame runs once per frame, before the layout.
func (s *state) gutterFrame() {
	s.basicCostFrame()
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
			if t.ed.Lens == nil {
				t.ed.Lens = s.lensFor(t.od)
			}
			if want := s.infoColumns(t.od); want != (t.ed.Info != nil) {
				if want {
					t.ed.Info = s.infoFor(t.od)
				} else {
					t.ed.Info = nil
				}
			}
		}
	}
	// A finished assembly is kept for the other user only while both the
	// columns and the 6502 panel are on.
	s.asmShare.SetKeep(s.asmInfo && s.prev.visible)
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
