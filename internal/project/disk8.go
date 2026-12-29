package project

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Drive8None is the only value of a target's `drive8` key (and of run's
// drive8 argument): the machine starts without drive 8.
const Drive8None = "none"

// MaxDisk8Len bounds the disk8 text.
const MaxDisk8Len = 512

// Issue keys of the disk8 and drive8 fields; the UI translates them (Arg is
// the value of the message).
const (
	KeyDrive8Value   = "prj_drive8_value"
	KeyDisk8Bad      = "prj_disk8_bad"
	KeyDisk8Conflict = "prj_disk8_conflict"
	KeyDisk8NotDisk  = "prj_disk8_not_disk"
	KeyDisk8Own      = "prj_disk8_own"
)

// IsDiskImageExt reports whether ext (with the dot) is a disk image
// extension a disk8 path may have.
func IsDiskImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".d64", ".d71", ".d81", ".g64":
		return true
	}
	return false
}

// CheckDisk8Path checks a disk8 value that is a path: a slash or backslash
// path inside the project (never absolute, no "..") to a disk image. It
// returns the clean slash form.
func CheckDisk8Path(s string) (string, error) {
	if len(s) > MaxDisk8Len {
		return "", fmt.Errorf("disk8 is longer than %d characters", MaxDisk8Len)
	}
	rel := strings.ReplaceAll(s, `\`, "/")
	if err := CheckRelPath(rel); err != nil {
		return "", fmt.Errorf("disk8 %q: %v", clipText(s), err)
	}
	if !IsDiskImageExt(filepath.Ext(rel)) {
		return "", fmt.Errorf("disk8 %q is not a disk image (.d64, .d71, .d81 or .g64)", clipText(s))
	}
	return rel, nil
}

func clipText(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}

// checkDisk8 validates the disk8 and drive8 keys of every target.
func checkDisk8(p *Project, fold bool, add addFunc) {
	for i := range p.Targets {
		t := &p.Targets[i]
		if t.Disk8 == "" && t.Drive8 == "" {
			continue
		}
		f := fmt.Sprintf("targets[%d]", i)
		if t.Drive8 != "" && t.Drive8 != Drive8None {
			add(f+".drive8", KeyDrive8Value, fmt.Sprintf("%q", clipText(t.Drive8)), `drive8 must be "none"`)
		}
		if t.Language == LangDisk || writesDisk(t) {
			add(f+".disk8", KeyDisk8Own, t.Name, "target %q is a disk run from drive 8; it cannot have disk8 or drive8", t.Name)
			continue
		}
		if t.Disk8 == "" {
			continue
		}
		if t.Drive8 == Drive8None {
			add(f+".disk8", KeyDisk8Conflict, "", `disk8 and drive8 = "none" exclude each other`)
		}
		if ref, ok := p.target(t.Disk8, fold); ok {
			if ref.Language != LangDisk || ref == t {
				add(f+".disk8", KeyDisk8NotDisk, fmt.Sprintf("%q", t.Disk8), "target %q is not a disk target", t.Disk8)
			}
			continue
		}
		if _, err := CheckDisk8Path(t.Disk8); err != nil {
			add(f+".disk8", KeyDisk8Bad, fmt.Sprintf("%q", clipText(t.Disk8)), "%v", err)
		}
	}
}
