package ui

import (
	"errors"

	"pagezero/internal/project"
)

// Drive code from the UI: a source file that is assembled for the 1541's CPU
// is marked in the project's [debug] drive_code list, so that a breakpoint in
// it is set in drive 8 and a stop there switches the debugger to the drive.
// The command writes pagezero.toml with a minimal edit (like the machine
// selector) so that nobody has to edit the list by hand. The Debug menu and
// the tab's context menu offer it; the toolbar's Computer / Drive 8 buttons
// and Debug > Switch Target pick the target once a session runs.

// driveCodeFile is the project-relative path of the file in the focused
// editor, or "" when there is none (no project, an implicit project or a
// file outside the project).
func (s *state) driveCodeFile() string {
	if s.ws.Project == nil || s.ws.Implicit || s.fgroup().cur() == nil {
		return ""
	}
	return s.relPath(s.fgroup().cur().od)
}

// driveCodeMarked says the focused file is drive code of the project.
func (s *state) driveCodeMarked() bool {
	rel := s.driveCodeFile()
	return rel != "" && s.ws.Project.IsDriveCode(rel)
}

// toggleDriveCode marks the focused file as drive code, or unmarks it.
func (s *state) toggleDriveCode() { s.setDriveCodeFile(s.driveCodeFile()) }

// tabDriveCodeItem is the row of a tab's context menu that marks the tab's
// file as drive code, or unmarks it.
func (s *state) tabDriveCodeItem(g *group, i int) menuItem {
	t := g.tabs[i]
	rel := ""
	if t.od != nil && s.ws.Project != nil && !s.ws.Implicit {
		rel = s.relPath(t.od)
	}
	label := s.tr.T("cmd_drivecode_on")
	if rel != "" && s.ws.Project.IsDriveCode(rel) {
		label = s.tr.T("cmd_drivecode_off")
	}
	return menuItem{label: label, disabled: rel == "", act: func() { s.setDriveCodeFile(rel) }}
}

// setDriveCodeFile flips the drive code mark of a project-relative file.
func (s *state) setDriveCodeFile(rel string) {
	if rel == "" {
		s.status = s.tr.T("status_drivecode_nofile")
		return
	}
	p := s.ws.Project
	if s.machineBusy() {
		s.status = s.tr.T("tb_machine_busy")
		return
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		s.status = msg
		return
	}
	if !s.saveAllThen(func() { s.setDriveCodeFile(rel) }) {
		return
	}
	on := !p.IsDriveCode(rel)
	switch err := project.SetDriveCode(p.Root, rel, on); {
	case errors.Is(err, project.ErrUnsafeEdit):
		s.tomlFailed(s.tr.T("status_drivecode_unsafe"), err)
		return
	case err != nil:
		s.tomlFailed(s.tr.TF("status_drivecode_failed", map[string]any{"Err": s.fileEditErr(err)}), err)
		return
	}
	s.tomlEdited()
	s.reloadProject()
	if on {
		s.status = s.tr.TF("status_drivecode_on", map[string]any{"File": rel})
	} else {
		s.status = s.tr.TF("status_drivecode_off", map[string]any{"File": rel})
	}
}

// driveCodeCmdTitle is the title of the toggle: it says what the command
// does to the focused file now.
func (s *state) driveCodeCmdTitle() string {
	if s.driveCodeMarked() {
		return s.tr.T("cmd_drivecode_off")
	}
	return s.tr.T("cmd_drivecode_on")
}
