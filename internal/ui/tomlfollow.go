package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/localhist"
	"pagezero/internal/project"
	"pagezero/internal/varalloc"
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
				s.followStatus(s.tr.TF("toml_follow_failed", map[string]any{"Err": s.osErrText(err)}))
			case n > 0:
				s.tomlEdited()
				s.reloadProject()
				s.followStatus(s.pluralWith("toml_follow_done", n, map[string]any{"N": n, "From": relFrom, "To": relTo}))
			}
		}
	})
}

// sideFilesFollow makes the other project files that name project paths
// follow a rename or a move: the "out" of vars.toml and the "snapshot" of the
// game tests in tests/. A file with unsaved changes in its tab is left alone.
// The edits are done off the UI thread.
func (s *state) sideFilesFollow(from, to string) {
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
	root := p.Root
	type job struct {
		rel  string
		keys []string
	}
	var jobs []job
	if _, err := os.Stat(filepath.Join(root, varalloc.FileName)); err == nil {
		jobs = append(jobs, job{varalloc.FileName, []string{"out"}})
	}
	for _, rel := range gameTestFiles(root) {
		jobs = append(jobs, job{rel, []string{"snapshot"}})
	}
	var run []job
	var skipped []string
	for _, j := range jobs {
		if od := s.docByPath(filepath.Join(root, filepath.FromSlash(j.rel))); od != nil && od.doc.Buf.Modified() {
			// Say so only when the file on disk names the path.
			if data, err := readCapped(filepath.Join(root, filepath.FromSlash(j.rel)), project.MaxFileSize); err == nil && strings.Contains(strings.ToLower(string(data)), strings.ToLower(relFrom)) {
				skipped = append(skipped, j.rel)
			}
			continue
		}
		run = append(run, j)
	}
	// vars.toml and the tests folder are found by name only: after a rename
	// they are no longer read, and the status says so.
	switch {
	case strings.EqualFold(relFrom, varalloc.FileName) && !strings.EqualFold(relTo, relFrom):
		s.status = s.tr.TF("side_follow_moved", map[string]any{"Name": varalloc.FileName})
	case strings.EqualFold(relFrom, gameTestDir) && !strings.EqualFold(relTo, relFrom):
		s.status = s.tr.TF("side_follow_moved", map[string]any{"Name": gameTestDir + "/"})
	}
	dirty := ""
	if len(skipped) > 0 {
		dirty = s.tr.TF("side_follow_dirty", map[string]any{"Files": strings.Join(skipped, ", ")})
		s.status = dirty
		s.followWarn = dirty
	}
	if len(run) == 0 {
		return
	}
	s.bg(func() func() {
		var changed, failed []string
		old := map[string][]byte{}
		for _, j := range run {
			j := j
			n, err := project.RenamePathsInKeep(root, j.rel, j.keys, relFrom, relTo, func(b []byte) { old[j.rel] = b })
			switch {
			case err != nil:
				cause := s.osErrText(err)
				switch {
				case errors.Is(err, project.ErrRenameOutside):
					cause = s.tr.T("side_follow_why_outside")
				case errors.Is(err, project.ErrRenameReadOnly):
					cause = s.tr.T("side_follow_why_readonly")
				}
				failed = append(failed, s.tr.TF("side_follow_failed", map[string]any{"Name": j.rel, "Cause": cause}))
			case n > 0:
				changed = append(changed, j.rel)
			}
		}
		return func() {
			for rel, data := range old {
				s.histKeepMode(filepath.Join(root, filepath.FromSlash(rel)), data, localhist.ActionReplace, true)
			}
			if len(failed) > 0 {
				s.followWarn = strings.TrimSpace(s.followWarn + " " + strings.Join(failed, " "))
				if len(changed) == 0 {
					s.followStatus(s.followWarn)
				}
			}
			for _, rel := range changed {
				s.docReloaded(filepath.Join(root, filepath.FromSlash(rel)))
			}
			if len(changed) > 0 {
				s.followStatus(s.tr.TF("side_follow_done", map[string]any{"Files": strings.Join(changed, ", "), "From": relFrom, "To": relTo}))
			}
		}
	})
}

// followStatus sets the status of a background step of a rename. The steps
// finish in any order, so the warning of the rename (a side file with unsaved
// edits was left alone) is added to every message and is never overwritten.
func (s *state) followStatus(msg string) {
	if s.followWarn != "" && !strings.Contains(msg, s.followWarn) {
		msg += " " + s.followWarn
	}
	s.status = msg
}
