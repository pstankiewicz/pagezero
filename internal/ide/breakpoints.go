package ide

import (
	"sort"
	"strings"
	"sync"

	"pagezero/internal/debuginfo"
	"pagezero/internal/editor/buffer"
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
	b := &Breakpoint{ID: s.next, File: file, Line: line}
	b.Resolved = s.lines == nil || len(s.lines.AddrsOf(file, line)) > 0
	s.insert(b)
	return true
}

// ToggleAddr adds a breakpoint on an instruction address or removes the one
// that is there. It reports whether there is one now.
func (s *Breakpoints) ToggleAddr(addr uint16) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	if i := s.find("", int(addr)); i >= 0 {
		s.items = append(s.items[:i], s.items[i+1:]...)
		return false
	}
	s.next++
	s.insert(&Breakpoint{ID: s.next, Line: int(addr), ByAddr: true, Resolved: true})
	return true
}

// GetAddr returns the breakpoint on an instruction address.
func (s *Breakpoints) GetAddr(addr uint16) (Breakpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find("", int(addr)); i >= 0 {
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
	f(s.items[i])
	s.seq++
	return true
}

// UpdateID is Update for a breakpoint known by its ID, wherever it is now.
func (s *Breakpoints) UpdateID(id int, f func(*Breakpoint)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.items {
		if b.ID == id {
			f(b)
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
			Ignore: b.Ignore, Log: b.Log, Disabled: b.Disabled, Addr: b.ByAddr})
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
		if st.Line < 1 && !st.Addr || s.find(file, st.Line) >= 0 {
			continue
		}
		s.next++
		b := &Breakpoint{ID: s.next, File: file, Line: st.Line, Condition: st.Condition,
			Ignore: st.Ignore, Log: st.Log, Disabled: st.Disabled, ByAddr: st.Addr}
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

// Shift moves the breakpoints of a file after an edit of its text, so that
// they stay on the lines they were set on. A breakpoint on a line that the
// edit deleted is dropped; one on the line where the edit began stays there,
// except when the edit pushed that line down (Enter at the start of it).
func (s *Breakpoints) Shift(file string, e buffer.Edit) {
	file = norm(file)
	s.mu.Lock()
	defer s.mu.Unlock()
	first := e.Line + 1 // 1-based line the edit begins on
	delta := e.Inserted - e.Removed
	changed := false
	out := s.items[:0]
	for _, b := range s.items {
		if b.File != file {
			out = append(out, b)
			continue
		}
		switch {
		case e.LineStart && e.Removed == 0:
			if b.Line >= first {
				b.Line += e.Inserted
				changed = true
			}
		case b.Line <= first:
		case b.Line <= first+e.Removed:
			changed = true
			continue // joined into the first line: gone
		default:
			b.Line += delta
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
}

// Resolve notes which breakpoints have code in the build that lines
// describes (nil for none), and clears what the previous session said about
// them.
func (s *Breakpoints) Resolve(lines Lines) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = lines
	for _, b := range s.items {
		b.Resolved = b.ByAddr || lines == nil || len(lines.AddrsOf(b.File, b.Line)) > 0
		b.Err = ""
	}
	s.seq++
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
