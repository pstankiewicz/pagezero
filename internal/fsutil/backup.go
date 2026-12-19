package fsutil

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// maxTempBase is the longest base name (in bytes) the temporary and backup
// names of a save carry. A file system takes 255 bytes in a name; the dot,
// ".pagezero-bak-" and the random digits of os.CreateTemp need about 25.
const maxTempBase = 200

const (
	tempMid   = ".pagezero-"
	backupMid = ".pagezero-bak-"
)

// tempBase is the base name of the file as it goes into a temporary name:
// the name itself, or for a long one its start (cut on a UTF-8 boundary), a
// "~" and a hash of the whole name, so two long names that start alike keep
// separate backups.
func tempBase(name string) string {
	if len(name) <= maxTempBase {
		return name
	}
	h := fnv.New32a()
	h.Write([]byte(name))
	n := maxTempBase - 9
	for n > 0 && !utf8.RuneStart(name[n]) {
		n--
	}
	return fmt.Sprintf("%s~%08x", name[:n], h.Sum32())
}

// tempPattern and backupPattern are the os.CreateTemp patterns of the
// temporary file and of the backup of a save of target.
func tempPattern(target string) string {
	return "." + tempBase(filepath.Base(target)) + tempMid + "*"
}

func backupPattern(target string) string {
	return "." + tempBase(filepath.Base(target)) + backupMid + "*"
}

// MaxBackupScan is the most directory entries a search for backups reads.
const MaxBackupScan = 4096

// BackupsOf returns the full paths of the hidden backups an interrupted
// in-place save of path left next to it (".name.pagezero-bak-NNN"). Only the
// backup pattern of this file is looked for, and at most MaxBackupScan
// entries of the folder are read.
func BackupsOf(path string) []string {
	target, _, err := ResolveLink(path)
	if err != nil {
		target = path
	}
	dir := filepath.Dir(target)
	prefix := "." + tempBase(filepath.Base(target)) + backupMid
	return scanBackups(dir, func(name string) bool { return isBackupSuffix(name, prefix) })
}

// BackupsIn returns the hidden backups of any file directly in dir (the
// same bounded scan, no subfolders).
func BackupsIn(dir string) []string {
	return scanBackups(dir, IsBackupName)
}

// IsBackupName reports whether name looks like ".something.pagezero-bak-NNN".
func IsBackupName(name string) bool {
	if !strings.HasPrefix(name, ".") {
		return false
	}
	i := strings.LastIndex(name, backupMid)
	return i > 1 && isBackupSuffix(name, name[:i+len(backupMid)])
}

// isBackupSuffix: name is prefix followed by one or more digits.
func isBackupSuffix(name, prefix string) bool {
	if !strings.HasPrefix(name, prefix) || len(name) == len(prefix) {
		return false
	}
	for _, c := range []byte(name[len(prefix):]) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func scanBackups(dir string, match func(string) bool) []string {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	for read := 0; read < MaxBackupScan; {
		ents, err := f.ReadDir(256)
		for _, e := range ents {
			if e.Type().IsRegular() && match(e.Name()) {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
		read += len(ents)
		if err != nil || len(ents) == 0 {
			break
		}
	}
	return out
}

// IsLeftoverName reports whether name is a hidden temporary or backup file of
// a PageZero writer: ".name.pagezero-<random>" (the safe writer and the
// build tools), ".name.pagezero-bak-NNN" (an interrupted in-place save) or the
// older ".pagezero-<random>.tmp". A crash can leave one next to the user's
// file. Project walkers skip these names (Find and Replace in Files, the
// explorer, the symbol index, the file tools) so no tool lists or rewrites
// them. The check is on the name only and is linear.
func IsLeftoverName(name string) bool {
	if len(name) < 2 || name[0] != '.' || name == ".pagezero-sha256" {
		return false
	}
	return strings.Contains(name, tempMid)
}
