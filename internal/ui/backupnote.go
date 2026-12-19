package ui

import (
	"os"
	"path/filepath"

	"pagezero/internal/editor/document"
)

// noteBackups tells about the hidden ".name.pagezero-bak-NNN" file an
// interrupted in-place save left (the process died after the file was
// truncated and before the new text was written; the backup holds the old
// text). found is the list of backups to name: the toast names the first and
// counts the rest. It offers Open Backup and Delete Backup; Delete asks first.
func (s *state) noteBackups(found []string, name string) {
	if len(found) == 0 {
		return
	}
	bak := found[0]
	text := s.tr.TF("backup_found", map[string]any{"Name": name, "Backup": filepath.Base(bak)})
	if n := len(found) - 1; n > 0 {
		text += s.tr.TF("backup_more", map[string]any{"Count": n})
	}
	s.notify(notice{kind: toastWarning, key: "backup:" + bak, text: text, sticky: true, acts: []toastAct{
		{label: s.tr.T("backup_open"), primary: true, act: func() { s.openPath(bak) }},
		{label: s.tr.T("backup_delete"), danger: true, act: func() { s.askDeleteBackup(bak, name) }},
	}})
}

// askDeleteBackup asks before the backup is removed; Cancel is the default.
func (s *state) askDeleteBackup(bak, name string) {
	s.showModal(s.tr.T("backup_delete_title"),
		s.tr.TF("backup_delete_msg", map[string]any{"Name": name, "Backup": filepath.Base(bak)}),
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true, def: true},
		modalBtn{label: s.tr.T("backup_delete"), danger: true, act: func() {
			if err := os.Remove(bak); err != nil && !os.IsNotExist(err) {
				s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(bak), "Err": s.osErrText(err)})
				return
			}
			s.status = s.tr.TF("backup_deleted", map[string]any{"Backup": filepath.Base(bak)})
		}})
}

// noteFileBackups looks for the backups of one file just opened (only its own
// backup name pattern, a bounded scan of its folder).
func (s *state) noteFileBackups(path string) {
	s.noteBackups(document.BackupsOf(path), filepath.Base(path))
}

// noteFolderBackups looks for backups of any file directly in the project
// folder just opened (a bounded scan of that folder only).
func (s *state) noteFolderBackups(dir string) {
	if dir == "" {
		return
	}
	found := document.BackupsIn(dir)
	if len(found) == 0 {
		return
	}
	s.noteBackups(found, s.backupOwner(found[0]))
}

// backupOwner is the name of the file a backup belongs to
// (".name.pagezero-bak-NNN" gives "name"); for a long name it is the start.
func (s *state) backupOwner(bak string) string {
	n := filepath.Base(bak)
	const mid = ".pagezero-bak-"
	for i := len(n) - len(mid); i > 1; i-- {
		if n[i:i+len(mid)] == mid {
			return n[1:i]
		}
	}
	return n
}
