package ide

import (
	"sort"
	"strings"
	"sync"

	"pagezero/internal/debuginfo"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/project"
)

// Breakpoint is a breakpoint the user set on a source line. It belongs to
// the file and the line, not to an address: addresses come from the last
// build ([Breakpoints.Resolve]) and change with every one.
type Breakpoint struct {
	ID   int    // stable for the life of the breakpoint, whatever line it moves to
	File string // project-relative, slash separated
	Line int    // 1-based

	Condition string // VICE monitor expression
	Ignore    int    // hits to skip before stopping
	Log       string // logpoint template; non-empty makes it a logpoint
	Disabled  bool

	// ByAddr marks a breakpoint on an instruction address (set by a click on
	// a row of the 6502 panel). File is empty and Line holds the address.
	ByAddr bool
	// SrcFile and SrcLine are the source line the address belonged to in the
	// last build, when it had one: after a rebuild the breakpoint follows the
	// line to its new address.
	SrcFile string
	SrcLine int

	// Unit is the disk drive (8 to 11) whose CPU the breakpoint is for; 0 for
	// the computer. A line breakpoint is a drive 8 one when its file is drive
	// code ([debug] drive_code); an address breakpoint keeps the target it
	// was set for.
	Unit int

	// Set by the last build and the debugger; not part of what the user set.
	Resolved bool   // the line has code in the last build
	Err      string // the debugger refused it
}

// Address is the address of a breakpoint set by address.
func (b Breakpoint) Address() (uint16, bool) { return uint16(b.Line), b.ByAddr }

// Conditional reports whether the mark is a diamond: a condition, an ignore
// count or a log message.
func (b Breakpoint) Conditional() bool {
	return b.Condition != "" || b.Log != "" || b.Ignore > 0
}

// Breakpoints is the set of breakpoints of the project session. It is kept
// in memory for the life of the window; nothing is written to pagezero.toml
// or to disk. It is safe for concurrent use: the UI edits it and the
// debugger goroutine reads and annotates it.
type Breakpoints struct {
	mu    sync.Mutex
	items []*Breakpoint // sorted by file, then line
	seq   uint64        // grows with every change
	next  int           // last id handed out
	// resolved is the debug information the Resolved flags come from.
	lines Lines
	// addrLines is the last debug information there was (a failed build does
	// not take it away): the address breakpoints follow it.
	addrLines Lines
	// driveProj is the project whose drive code files ([debug] drive_code)
	// make line breakpoints drive 8 ones (nil: none).
	driveProj *project.Project
}

// DriveUnit is the drive of the project's drive code.
const DriveUnit = 8

// SetProject tells the store the open project: the line breakpoints in its
// drive code files are drive 8 breakpoints. nil: no drive code.
func (s *Breakpoints) SetProject(p *project.Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p == s.driveProj {
		return
	}
	s.driveProj = p
	for _, b := range s.items {
		if !b.ByAddr {
			b.Unit = s.lineUnit(b.File)
		}
	}
	s.seq++
}

// DriveCode says whether a file is drive code of the project set with
// SetProject; nil without drive code.
func (s *Breakpoints) DriveCode() func(file string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.driveProj; p != nil && len(p.Debug.DriveCode) > 0 {
		return p.IsDriveCode
	}
	return nil
}

// lineUnitOf is lineUnit with the lock: the drive a file's code runs on.
func (s *Breakpoints) lineUnitOf(file string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lineUnit(file)
}

// LineUnit is the drive (8) whose CPU runs a file's code, or 0 for the
// computer.
func (s *Breakpoints) LineUnit(file string) int { return s.lineUnitOf(file) }

func (s *Breakpoints) lineUnit(file string) int {
	if s.driveProj.IsDriveCode(file) {
		return DriveUnit
	}
	return 0
}

// findAddr finds the address breakpoint of a unit.
func (s *Breakpoints) findAddr(unit int, addr uint16) int {
	i := sort.Search(len(s.items), func(i int) bool {
		b := s.items[i]
		return b.File > "" || b.File == "" && b.Line >= int(addr)
	})
	for ; i < len(s.items) && s.items[i].File == "" && s.items[i].Line == int(addr); i++ {
		if s.items[i].Unit == unit {
			return i
		}
	}
	return -1
}

// Lines is the part of a debuginfo.Info the breakpoints need, as adapted by
// [NewLines]. It is the same interface the debugger takes.
type Lines interface {
	AddrsOf(file string, line int) []uint16
	LineAt(addr uint16) (file string, line int, ok bool)
}

// Seq changes whenever the set or a breakpoint in it changes.
func (s *Breakpoints) Seq() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seq
}

func norm(file string) string { return strings.ReplaceAll(file, `\`, "/") }

func (s *Breakpoints) find(file string, line int) int {
	i := sort.Search(len(s.items), func(i int) bool {
		b := s.items[i]
		return b.File > file || b.File == file && b.Line >= line
	})
	if i < len(s.items) && s.items[i].File == file && s.items[i].Line == line {
		return i
	}
	return -1
}

func (s *Breakpoints) insert(b *Breakpoint) {
	i := sort.Search(len(s.items), func(i int) bool {
		x := s.items[i]
		return x.File > b.File || x.File == b.File && x.Line >= b.Line
	})
	s.items = append(s.items, nil)
	copy(s.items[i+1:], s.items[i:])
	s.items[i] = b
}

// Toggle adds a breakpoint on the line or removes the one that is there. It
// reports whether there is one now.
func (s *Breakpoints) Toggle(file string, line int) bool {
	file = norm(file)
	if file == "" {
		return false // an empty file is the key of the address breakpoints
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	if i := s.find(file, line); i >= 0 {
		s.items = append(s.items[:i], s.items[i+1:]...)
		return false
	}
	s.next++
	b := &Breakpoint{ID: s.next, File: file, Line: line, Unit: s.lineUnit(file)}
	b.Resolved = s.lines == nil || len(s.lines.AddrsOf(file, line)) > 0
	s.insert(b)
	return true
}

// ToggleAddr adds a breakpoint on an instruction address or removes the one
// that is there. It reports whether there is one now.
func (s *Breakpoints) ToggleAddr(addr uint16) bool { return s.ToggleAddrUnit(addr, 0) }

// ToggleAddrUnit is ToggleAddr for the CPU of a drive (unit 8 to 11; 0 is
// the computer): the address is the drive's.
func (s *Breakpoints) ToggleAddrUnit(addr uint16, unit int) bool {
	if unit != 0 && (unit < 8 || unit > 11) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	if i := s.findAddr(unit, addr); i >= 0 {
		s.items = append(s.items[:i], s.items[i+1:]...)
		return false
	}
	s.next++
	b := &Breakpoint{ID: s.next, Line: int(addr), ByAddr: true, Resolved: true, Unit: unit}
	if unit == 0 {
		s.linkSource(b)
	}
	s.insert(b)
	return true
}

// GetAddr returns the breakpoint on an instruction address of the computer.
func (s *Breakpoints) GetAddr(addr uint16) (Breakpoint, bool) { return s.GetAddrUnit(addr, 0) }

// GetAddrUnit returns the breakpoint on an address of a unit's CPU.
func (s *Breakpoints) GetAddrUnit(addr uint16, unit int) (Breakpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.findAddr(unit, addr); i >= 0 {
		return *s.items[i], true
	}
	return Breakpoint{}, false
}

// Get returns the breakpoint on a line.
func (s *Breakpoints) Get(file string, line int) (Breakpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(norm(file), line); i >= 0 {
		return *s.items[i], true
	}
	return Breakpoint{}, false
}

// Update changes a breakpoint with f. It reports whether there is one.
func (s *Breakpoints) Update(file string, line int, f func(*Breakpoint)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.find(norm(file), line)
	if i < 0 {
		return false
	}
	applyEdit(s.items[i], f)
	s.seq++
	return true
}

// applyEdit runs f on b. A refusal the debugger gave belongs to the settings
// that were refused: when f changes the condition, the ignore count or the
// log message, the old refusal is dropped so the new settings are tried.
func applyEdit(b *Breakpoint, f func(*Breakpoint)) {
	cond, ignore, log := b.Condition, b.Ignore, b.Log
	f(b)
	if b.Condition != cond || b.Ignore != ignore || b.Log != log {
		b.Err = ""
	}
}

// UpdateID is Update for a breakpoint known by its ID, wherever it is now.
func (s *Breakpoints) UpdateID(id int, f func(*Breakpoint)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.items {
		if b.ID == id {
			applyEdit(b, f)
			s.seq++
			return true
		}
	}
	return false
}

// Export returns what the user set, to be saved in the session.
func (s *Breakpoints) Export() []BreakpointState {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []BreakpointState
	for _, b := range s.items {
		out = append(out, BreakpointState{File: b.File, Line: b.Line, Condition: b.Condition,
			Ignore: b.Ignore, Log: b.Log, Disabled: b.Disabled, Addr: b.ByAddr, Unit: b.Unit})
	}
	return out
}

// Restore replaces all breakpoints with saved ones (nil clears them). They
// are not resolved: the next build does that.
func (s *Breakpoints) Restore(saved []BreakpointState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = nil
	s.seq++
	for _, st := range saved {
		file := norm(st.File)
		if st.Addr {
			file = ""
		}
		if st.Line < 1 && !st.Addr || !st.Addr && s.find(file, st.Line) >= 0 || st.Addr && s.findAddr(st.Unit, uint16(st.Line)) >= 0 {
			continue
		}
		s.next++
		b := &Breakpoint{ID: s.next, File: file, Line: st.Line, Condition: st.Condition,
			Ignore: st.Ignore, Log: st.Log, Disabled: st.Disabled, ByAddr: st.Addr, Unit: st.Unit}
		if !st.Addr {
			b.Unit = s.lineUnit(file)
		}
		b.Resolved = st.Addr || s.lines == nil || len(s.lines.AddrsOf(file, st.Line)) > 0
		s.insert(b)
	}
}

// Remove deletes the breakpoint on a line.
func (s *Breakpoints) Remove(file string, line int) {
	file = norm(file)
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(file, line); i >= 0 {
		s.items = append(s.items[:i], s.items[i+1:]...)
		s.seq++
	}
}

// List returns a copy of all breakpoints in file and line order.
func (s *Breakpoints) List() []Breakpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Breakpoint, len(s.items))
	for i, b := range s.items {
		out[i] = *b
	}
	return out
}

// Len is the number of breakpoints.
func (s *Breakpoints) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.items)
}

// InFile returns the 1-based lines of a file that have a breakpoint, with
// what is known about each. The UI asks for it once per frame for the file it
// shows.
func (s *Breakpoints) InFile(file string, dst map[int]Breakpoint) map[int]Breakpoint {
	file = norm(file)
	s.mu.Lock()
	defer s.mu.Unlock()
	if dst == nil {
		dst = map[int]Breakpoint{}
	}
	clear(dst)
	i := sort.Search(len(s.items), func(i int) bool { return s.items[i].File >= file })
	for ; i < len(s.items) && s.items[i].File == file; i++ {
		if !s.items[i].ByAddr {
			dst[s.items[i].Line] = *s.items[i]
		}
	}
	return dst
}

// ShiftedLine says where the 1-based line of a file goes when an edit changes
// its text, and whether it survives: a line the edit deleted is gone; one on
// the line where the edit began stays there, except when the edit pushed that
// line down (Enter at the start of it). When the edit took out whole lines
// (see [buffer.Edit.WholeLines]) those lines are the deleted ones and the line
// after them only moves; the first one stays when it was rewritten rather
// than deleted. A line that a move took along (see [buffer.Edit.Moved]) goes
// with it. Breakpoints and bookmarks follow their lines with it.
func ShiftedLine(line int, e buffer.Edit) (to int, kept bool) {
	first := e.Line + 1 // 1-based line the edit begins on
	switch {
	case e.Moved:
		return e.MovedLine(line-1) + 1, true
	case e.WholeLines:
		switch {
		case line < first, line == first && e.Inserted > 0:
			return line, true
		case line < first+e.Removed:
			return 0, false
		}
		return line + e.Inserted - e.Removed, true
	case e.LineStart && e.Removed == 0:
		if line >= first {
			return line + e.Inserted, true
		}
		return line, true
	case line <= first:
		return line, true
	case line <= first+e.Removed:
		return 0, false // joined into the first line: gone
	}
	return line + e.Inserted - e.Removed, true
}

// Shift moves the breakpoints of a file after an edit of its text, so that
// they stay on the lines they were set on. A breakpoint on a line that the
// edit deleted is dropped (see [ShiftedLine]).
func (s *Breakpoints) Shift(file string, e buffer.Edit) { s.ShiftDropped(file, e) }

// ShiftDropped is Shift that returns copies of the breakpoints it dropped,
// with the lines they had before the edit, for an undo to put back (see
// PutBack).
func (s *Breakpoints) ShiftDropped(file string, e buffer.Edit) (dropped []Breakpoint) {
	file = norm(file)
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	out := s.items[:0]
	for _, b := range s.items {
		if b.File != file {
			out = append(out, b)
			continue
		}
		to, kept := ShiftedLine(b.Line, e)
		if !kept {
			changed = true
			dropped = append(dropped, *b)
			continue
		}
		if to != b.Line {
			b.Line = to
			changed = true
		}
		out = append(out, b)
	}
	for i := len(out); i < len(s.items); i++ {
		s.items[i] = nil
	}
	s.items = out
	if changed {
		sort.SliceStable(s.items, func(i, j int) bool {
			a, b := s.items[i], s.items[j]
			return a.File < b.File || a.File == b.File && a.Line < b.Line
		})
		s.seq++
	}
	return dropped
}

// PutBack puts breakpoints that an edit dropped back on their lines of file
// (an undo of the edit): with their condition, ignore count, log message,
// enabled state and id, so that a debug session that still has them goes on
// as before. A line that has a breakpoint keeps it. It returns how many were
// put back.
func (s *Breakpoints) PutBack(file string, list []Breakpoint) int {
	file = norm(file)
	if file == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, b := range list {
		if b.ByAddr || b.Line < 1 || s.find(file, b.Line) >= 0 {
			continue
		}
		nb := b
		nb.File = file
		if nb.ID <= 0 || nb.ID > s.next || s.hasID(nb.ID) {
			s.next++
			nb.ID = s.next
		}
		s.insert(&nb)
		n++
	}
	if n > 0 {
		s.seq++
	}
	return n
}

func (s *Breakpoints) hasID(id int) bool {
	for _, b := range s.items {
		if b.ID == id {
			return true
		}
	}
	return false
}

// Resolve notes which breakpoints have code in the build that lines
// describes (nil for none), and clears what the previous session said about
// them.
//
// A breakpoint on an address follows its source line: the address of the line
// in the new build is its new address. When the line has no code any more it
// stays where it was and is marked as not resolved.
func (s *Breakpoints) Resolve(lines Lines) { s.ResolveDrive(lines, nil) }

// ResolveDrive is Resolve with the drive code's lines apart (see
// NewDriveLines): drive 8 line breakpoints are resolved against drive.
func (s *Breakpoints) ResolveDrive(lines, drive Lines) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = lines
	moved := false
	for _, b := range s.items {
		b.Err = ""
		if b.ByAddr && b.Unit != 0 {
			b.Resolved = true // a drive address: no source line to follow
			continue
		}
		if !b.ByAddr {
			b.Unit = s.lineUnit(b.File)
			l := lines
			if b.Unit != 0 && lines != nil {
				l = drive
			}
			b.Resolved = lines == nil || l != nil && len(l.AddrsOf(b.File, b.Line)) > 0
			continue
		}
		if lines == nil {
			continue // no build to follow
		}
		if b.SrcFile == "" {
			s.linkSource(b) // from the build before this one
		}
		if b.SrcFile == "" {
			b.Resolved = true // no line: the address is all there is
			continue
		}
		addrs := lines.AddrsOf(b.SrcFile, b.SrcLine)
		if len(addrs) == 0 {
			b.Resolved = false
			continue
		}
		b.Resolved = true
		keep := false
		for _, a := range addrs {
			keep = keep || int(a) == b.Line
		}
		if !keep {
			b.Line = int(addrs[0])
			moved = true
		}
	}
	if moved {
		s.restoreOrder()
	}
	if lines != nil {
		s.addrLines = lines
	}
	for _, b := range s.items {
		if b.ByAddr && b.Unit == 0 && b.SrcFile == "" {
			s.linkSource(b) // from the new build
		}
	}
	s.seq++
}

// linkSource notes the source line of the address of a breakpoint, from the
// last debug information.
func (s *Breakpoints) linkSource(b *Breakpoint) {
	if s.addrLines == nil {
		return
	}
	if f, l, ok := s.addrLines.LineAt(uint16(b.Line)); ok {
		b.SrcFile, b.SrcLine = f, l
	}
}

// restoreOrder sorts the breakpoints again after an address changed and drops
// the address breakpoints that landed on one already there.
func (s *Breakpoints) restoreOrder() {
	sort.SliceStable(s.items, func(i, j int) bool {
		a, b := s.items[i], s.items[j]
		return a.File < b.File || a.File == b.File && a.Line < b.Line
	})
	out := s.items[:0]
	for _, b := range s.items {
		if n := len(out); n > 0 && b.ByAddr && out[n-1].ByAddr && out[n-1].Line == b.Line && out[n-1].Unit == b.Unit {
			continue
		}
		out = append(out, b)
	}
	s.items = out
}

// lineSource adapts a debuginfo.Info to [Lines]: the address of a source
// line is the start of each range the line produced.
type lineSource struct{ in *debuginfo.Info }

// NewLines adapts the debug information of a build to the debugger's Lines.
// A nil info gives nil.
func NewLines(in *debuginfo.Info) Lines {
	if in == nil {
		return nil
	}
	return lineSource{in}
}

func (l lineSource) AddrsOf(file string, line int) []uint16 {
	var out []uint16
	for _, r := range l.in.AddrsOf(file, line) {
		if r.Start < 0x10000 {
			out = append(out, uint16(r.Start))
		}
	}
	return out
}

func (l lineSource) LineAt(addr uint16) (string, int, bool) {
	loc, ok := l.in.LineAt(addr)
	return loc.File, loc.Line, ok
}

// basicSource maps source lines to BASIC line numbers and back: the debugger
// uses BASIC line numbers where it uses addresses for machine code.
type basicSource struct{ in *debuginfo.Info }

// NewBasicLines adapts the debug information of a BASIC build.
func NewBasicLines(in *debuginfo.Info) Lines {
	if in == nil {
		return nil
	}
	return basicSource{in}
}

func (l basicSource) AddrsOf(file string, line int) []uint16 {
	var out []uint16
	for _, r := range l.in.AddrsOf(file, line) {
		if r.Start >= 0x10000 {
			continue
		}
		if loc, ok := l.in.LineAt(uint16(r.Start)); ok && loc.Basic > 0 && loc.Basic <= 0xFFFF {
			out = append(out, uint16(loc.Basic))
		}
	}
	return out
}

func (l basicSource) LineAt(number uint16) (string, int, bool) {
	rs := l.in.AddrsOfBasic(int(number))
	if len(rs) == 0 || rs[0].Start >= 0x10000 {
		return "", 0, false
	}
	loc, ok := l.in.LineAt(uint16(rs[0].Start))
	return loc.File, loc.Line, ok
}

// MoveFiles follows a rename or a move: the line breakpoints of the file
// from, or of a file under the folder from, go to the same place under to.
// Both are project-relative, slash separated. It returns how many moved.
func (s *Breakpoints) MoveFiles(from, to string) int {
	from, to = strings.TrimSuffix(norm(from), "/"), strings.TrimSuffix(norm(to), "/")
	if from == "" || to == "" || from == to {
		return 0
	}
	re := func(f string) (string, bool) {
		switch {
		case f == from:
			return to, true
		case strings.HasPrefix(f, from+"/"):
			return to + f[len(from):], true
		}
		return f, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, b := range s.items {
		if b.ByAddr {
			if nf, ok := re(b.SrcFile); ok {
				b.SrcFile = nf
				n++
			}
			continue
		}
		if nf, ok := re(b.File); ok {
			b.File = nf
			n++
		}
	}
	if n > 0 {
		s.restoreOrder()
		s.seq++
	}
	return n
}

// LineCode reports whether the line has code in the last build: known is
// false when there is no build yet (nothing can be said), and then has is
// false too. A line breakpoint on a line without code never hits.
func (s *Breakpoints) LineCode(file string, line int) (known, has bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lines == nil {
		return false, false
	}
	return true, len(s.lines.AddrsOf(norm(file), line)) > 0
}

// NextCodeLine returns the first line after from, up to and including to,
// that has code in the last build. The structured BASIC's "sub" line has no
// generated line, for example: its first statement is the line to stop at.
func (s *Breakpoints) NextCodeLine(file string, from, to int) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lines == nil {
		return 0, false
	}
	file = norm(file)
	for l := from + 1; l <= to; l++ {
		if len(s.lines.AddrsOf(file, l)) > 0 {
			return l, true
		}
	}
	return 0, false
}

// Unresolved lists the line breakpoints without code in the last build (empty
// without a build): they are kept, but never hit.
func (s *Breakpoints) Unresolved() []Breakpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lines == nil {
		return nil
	}
	var out []Breakpoint
	for _, b := range s.items {
		if !b.ByAddr && !b.Resolved {
			out = append(out, *b)
		}
	}
	return out
}
