package ide

import (
	"sort"

	"pagezero/internal/debuginfo"
)

// Drive code ([debug] drive_code in pagezero.toml) is assembled with the
// drive's addresses (!pseudopc / .logical), so its lines sit in the same
// debug information as the computer's, at addresses of the drive's memory.
// The two views below split them: the computer's Lines never name a drive
// code line, the drive's only those.

// splitLines is the computer's view: lines of drive code have no addresses
// and no address maps to them.
type splitLines struct {
	Lines
	drive func(file string) bool
}

// NewComputerLines is NewLines without the lines of drive code files.
func NewComputerLines(in *debuginfo.Info, drive func(file string) bool) Lines {
	l := NewLines(in)
	if l == nil || drive == nil {
		return l
	}
	return splitLines{l, drive}
}

func (l splitLines) AddrsOf(file string, line int) []uint16 {
	if l.drive(file) {
		return nil
	}
	return l.Lines.AddrsOf(file, line)
}

func (l splitLines) LineAt(addr uint16) (string, int, bool) {
	f, n, ok := l.Lines.LineAt(addr)
	if !ok || l.drive(f) {
		return "", 0, false
	}
	return f, n, true
}

// driveLines maps the lines of drive code files to drive addresses and back.
type driveLines struct {
	in     *debuginfo.Info
	drive  func(file string) bool
	ranges []debuginfo.LineRange // sorted by Start, only drive code
}

// NewDriveLines maps the lines of drive code files (drive says which files
// are) to the drive's addresses. nil without drive code.
func NewDriveLines(in *debuginfo.Info, drive func(file string) bool) Lines {
	if in == nil || drive == nil {
		return nil
	}
	l := driveLines{in: in, drive: drive}
	for _, r := range in.LineRanges() {
		if r.Start < 0x10000 && drive(r.Loc.File) {
			l.ranges = append(l.ranges, r)
		}
	}
	if len(l.ranges) == 0 {
		return nil
	}
	sort.Slice(l.ranges, func(i, j int) bool { return l.ranges[i].Start < l.ranges[j].Start })
	return l
}

func (l driveLines) AddrsOf(file string, line int) []uint16 {
	if !l.drive(file) {
		return nil
	}
	var out []uint16
	for _, r := range l.in.AddrsOf(file, line) {
		if r.Start < 0x10000 {
			out = append(out, uint16(r.Start))
		}
	}
	return out
}

func (l driveLines) LineAt(addr uint16) (string, int, bool) {
	a := uint32(addr)
	i := sort.Search(len(l.ranges), func(i int) bool { return l.ranges[i].Start > a })
	if i == 0 || a >= l.ranges[i-1].End {
		return "", 0, false
	}
	loc := l.ranges[i-1].Loc
	return loc.File, loc.Line, true
}
