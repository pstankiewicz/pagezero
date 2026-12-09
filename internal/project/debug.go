package project

import (
	"fmt"
	"strings"
)

// Debug holds settings of the debugger:
//
//	[debug]
//	drive_code = ["src/drive.asm"]   # sources assembled for the 1541's CPU
//
// DriveCode lists the source files whose code runs inside disk drive 8 (a
// fast loader's drive part, uploaded with M-W and started with M-E). The
// assembler places it at the drive's addresses (!pseudopc $0500 { ... },
// .logical $0500 ... .here), so the addresses of their lines are drive
// addresses: a breakpoint on such a line is set in drive 8's memory and a
// stop there shows the line. Only files are named, never programs.
type Debug struct {
	DriveCode []string `toml:"drive_code"`
}

// MaxDriveCode bounds the files of drive_code.
const MaxDriveCode = 64

// IsDriveCode reports whether a project-relative, slash-separated path is
// one of the drive code files (compared without regard to case where the
// file system folds it).
func (p *Project) IsDriveCode(rel string) bool {
	if p == nil || len(p.Debug.DriveCode) == 0 {
		return false
	}
	rel = strings.ReplaceAll(rel, `\`, "/")
	fold := FoldCase()
	for _, f := range p.Debug.DriveCode {
		if f == rel || fold && strings.EqualFold(f, rel) {
			return true
		}
	}
	return false
}

func checkDebug(d *Debug, add func(field, key, arg, format string, args ...any), addErr func(field string, err error)) {
	if len(d.DriveCode) > MaxDriveCode {
		add("debug.drive_code", "prj_drive_code_many", fmt.Sprint(MaxDriveCode), "too many drive code files (limit %d)", MaxDriveCode)
		return
	}
	for i, f := range d.DriveCode {
		if err := CheckRelPath(f); err != nil {
			addErr(fmt.Sprintf("debug.drive_code[%d]", i), err)
		}
	}
}
