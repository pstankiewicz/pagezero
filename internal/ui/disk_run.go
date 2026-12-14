package ui

import (
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/disk"
)

// Run in the Disk tab. Both actions go through runProgramEntry, the path that
// runs a program: the whole image is autostarted by VICE (its first program),
// and so is the image for the selected PRG, with that file chosen, so the
// program can load the other files of the disk. Only a view VICE cannot start
// a file of (a partition of a 1581, a tape image) falls back to taking the PRG
// off the image into a temporary folder and running it alone.

// diskRunDisk runs the image: unsaved changes are saved first, so the
// emulator sees what the tab shows.
func (s *state) diskRunDisk(t *diskTab) {
	if !s.diskRunnable() {
		return
	}
	if t.modified() && !s.saveDiskTab(t) {
		return
	}
	s.runProgram(t.path)
}

// diskRunEntry runs the selected PRG of the image.
func (s *state) diskRunEntry(t *diskTab) {
	if !s.diskRunnable() {
		return
	}
	if t.sel < 0 || t.sel >= len(t.ents) {
		s.status = s.tr.T("disk_run_no_prg")
		return
	}
	if e := t.ents[t.sel]; e.Type != disk.PRG || !e.Closed {
		s.status = s.tr.T("disk_run_no_prg")
		return
	}
	if autostartable(t) {
		if t.modified() && !s.saveDiskTab(t) {
			return
		}
		// VICE numbers the directory entries from 1, separators included.
		s.runProgramEntry(t.path, uint16(t.sel+1))
		return
	}
	_, data, err := t.exportEntry(t.sel)
	if err != nil {
		s.diskFail(err)
		return
	}
	s.cleanRunDir()
	dir, err := os.MkdirTemp("", "pagezero-run-")
	if err != nil {
		s.diskFail(err)
		return
	}
	s.disk.runDir = dir
	p := filepath.Join(dir, "run.prg")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		s.diskFail(err)
		return
	}
	s.runProgram(p)
}

// autostartable says whether VICE can start a chosen file of the tab's image:
// a disk image shown from its root, whose directory is what VICE counts.
func autostartable(t *diskTab) bool {
	if len(t.trail) > 0 {
		return false
	}
	switch strings.ToLower(filepath.Ext(t.path)) {
	case ".d64", ".d71", ".d81":
		return true
	}
	return false
}

// diskRunnable says whether VICE can be started from here; the status bar
// tells why not.
func (s *state) diskRunnable() bool {
	// No project, or a project made up for one file, is fine: the image is
	// what runs. A project of another machine than the C64 is not.
	if s.ws.Project != nil && !s.ws.Project.IsC64() {
		s.status = s.tr.T("disk_run_no_project")
		return false
	}
	return true
}

// cleanRunDir removes the folder of the previous run.
func (s *state) cleanRunDir() {
	if s.disk.runDir != "" {
		_ = os.RemoveAll(s.disk.runDir)
		s.disk.runDir = ""
	}
}
