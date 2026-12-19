package document

import "pagezero/internal/fsutil"

// MaxBackupScan is the most directory entries a search for backups reads.
const MaxBackupScan = fsutil.MaxBackupScan

// BackupsOf returns the full paths of the hidden backups an interrupted
// in-place save of path left next to it (see fsutil.BackupsOf).
func BackupsOf(path string) []string { return fsutil.BackupsOf(path) }

// BackupsIn returns the hidden backups of any file directly in dir.
func BackupsIn(dir string) []string { return fsutil.BackupsIn(dir) }

// IsBackupName reports whether name looks like ".something.pagezero-bak-NNN".
func IsBackupName(name string) bool { return fsutil.IsBackupName(name) }
