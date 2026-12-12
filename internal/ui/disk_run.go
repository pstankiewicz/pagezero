package ui

import (
	"os"
	"path/filepath"

	"pagezero/internal/disk"
)

// Run in the Disk tab. Both actions go through runProgram, the path that runs
// an exported PRG: the whole image is autostarted by VICE (its first
// program), the selected PRG is taken off the image into a temporary folder
// and run alone.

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

// diskRunnable says whether VICE can be started from here; the status bar
// tells why not.
func (s *state) diskRunnable() bool {
	if s.ws.Project == nil || s.ws.Implicit || !s.ws.Project.IsC64() {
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
