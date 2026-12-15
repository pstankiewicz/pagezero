package ui

import (
	"errors"
	"path/filepath"

	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// A folder without pagezero.toml has nothing to build. Instead of a dead end,
// Build and Run offer to make the file: one target for the main source file
// of the folder, when that is obvious. The file names no program.

// folderWithoutProject reports whether a folder is open that has no project
// file (a broken pagezero.toml is not that case).
func (s *state) folderWithoutProject() bool {
	return s.wsLoaded && s.ws.Project == nil && s.ws.Err == nil && s.exp.rootPath() != ""
}

// offerProjectFile asks to make pagezero.toml for the open folder and then
// to start the job. It reports whether it handled the press: false means the
// folder is not one to offer it for.
func (s *state) offerProjectFile(kind jobKind) bool {
	if !s.folderWithoutProject() {
		return false
	}
	root := s.exp.rootPath()
	src, err := ide.GuessMainSource(root)
	switch {
	case errors.Is(err, ide.ErrNoMainSource):
		s.status = s.tr.T("noproj_no_source")
		return true
	case errors.Is(err, ide.ErrAmbiguousSource):
		s.status = s.tr.T("noproj_ambiguous")
		return true
	case err != nil:
		s.status = s.tr.TF("noproj_error", map[string]any{"Err": s.osErrText(err)})
		return true
	}
	s.showModal(s.tr.T("noproj_title"), s.tr.TF("noproj_message", map[string]any{"File": filepath.ToSlash(src), "Name": project.FileName}),
		modalBtn{label: s.tr.TF("noproj_create", map[string]any{"Name": project.FileName}), def: true, act: func() { s.createProjectFile(root, kind) }},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
	return true
}

// createProjectFile writes pagezero.toml into root, loads the project and
// starts the job that asked for it.
func (s *state) createProjectFile(root string, kind jobKind) {
	if _, err := ide.WriteDefaultProject(root); err != nil {
		s.status = s.tr.TF("noproj_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	s.afterLoad = func() { s.startJob(kind) }
	s.wsLoaded = false
	s.discover(root)
}
