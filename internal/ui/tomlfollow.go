package ui

import (
	"path/filepath"

	"pagezero/internal/project"
)

// tomlFollow makes pagezero.toml follow a rename or a move of a file or
// folder: the sources, the music, loader and disk files and the other paths
// it names are changed to the new place. The edit is done off the UI thread,
// one after the other, and the status line says what was updated. Undo of a
// move comes here too, with the two paths swapped. A pagezero.toml with
// unsaved changes in its tab is left alone and the status says so.
func (s *state) tomlFollow(from, to string) {
	p := s.ws.Project
	if p == nil {
		return
	}
	relFrom, ok1 := p.Rel(from)
	relTo, ok2 := p.Rel(to)
	if !ok1 || !ok2 {
		return
	}
	relFrom, relTo = filepath.ToSlash(relFrom), filepath.ToSlash(relTo)
	if relFrom == project.FileName {
		return
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		if len(p.Targets) > 0 { // there may be paths to follow; say it only then
			s.status = s.tr.T("toml_follow_dirty")
		}
		return
	}
	root := p.Root
	e := &s.exp
	prev := e.tomlDone
	done := make(chan struct{})
	e.tomlDone = done
	s.bg(func() func() {
		defer close(done)
		if prev != nil {
			<-prev
		}
		n, err := project.RenamePaths(root, relFrom, relTo)
		return func() {
			switch {
			case err != nil:
				s.status = s.tr.TF("toml_follow_failed", map[string]any{"Err": s.osErrText(err)})
			case n > 0:
				s.tomlEdited()
				s.reloadProject()
				s.status = s.pluralWith("toml_follow_done", n, map[string]any{"N": n, "From": relFrom, "To": relTo})
			}
		}
	})
}
