package ide

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/editor/buffer"
)

// Limits of the bookmarks.
const (
	// MaxBookmarks is the most bookmarks a project (and a saved session)
	// keeps.
	MaxBookmarks = 500
	// MaxBookmarkName is the longest name of a bookmark, in characters.
	MaxBookmarkName = 80
	// maxBookmarkLine bounds a saved line number.
	maxBookmarkLine = 1 << 24
)

// Bookmark is a named or unnamed mark on a source line. It belongs to the
// file and the line and follows the line when the text above it changes.
type Bookmark struct {
	// File is the project-relative, slash separated path of the file. A file
	// outside the project (or any file when no folder is open) has its
	// absolute path with slashes; such a bookmark lives for the session and
	// is never saved.
	File string
	Line int // 1-based
	Name string
}

// BookmarkState is one saved bookmark.
type BookmarkState struct {
	File string `json:"file"` // project-relative, slash separated
	Line int    `json:"line"` // 1-based
	Name string `json:"name,omitempty"`
}

// Bookmarks is the set of bookmarks of the window, in file and line order.
// Only the UI goroutine uses it. The bookmarks of the project are kept in
// the session (see WorkspaceState) and come back with the project.
type Bookmarks struct {
	items []Bookmark // sorted by file, then line
	seq   uint64     // grows with every change
}

// IsAbsBookmarkFile says a bookmark file key is an absolute path (a session
// only bookmark).
func IsAbsBookmarkFile(f string) bool {
	return strings.HasPrefix(f, "/") || len(f) > 1 && f[1] == ':'
}

// CleanBookmarkName trims a name, turns control characters into spaces and
// cuts it to MaxBookmarkName characters.
func CleanBookmarkName(n string) string {
	if !utf8.ValidString(n) {
		n = strings.ToValidUTF8(n, "")
	}
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, n)
	n = strings.TrimSpace(n)
	if utf8.RuneCountInString(n) > MaxBookmarkName {
		r := []rune(n)
		n = strings.TrimSpace(string(r[:MaxBookmarkName]))
	}
	return n
}

// Seq changes whenever the set or a bookmark in it changes.
func (s *Bookmarks) Seq() uint64 { return s.seq }

// Len is the number of bookmarks.
func (s *Bookmarks) Len() int { return len(s.items) }

// List returns a copy of all bookmarks in file and line order.
func (s *Bookmarks) List() []Bookmark { return append([]Bookmark(nil), s.items...) }

// search is the index of the first bookmark at or after (file, line).
func (s *Bookmarks) search(file string, line int) int {
	return sort.Search(len(s.items), func(i int) bool {
		b := s.items[i]
		return b.File > file || b.File == file && b.Line >= line
	})
}

func (s *Bookmarks) find(file string, line int) int {
	i := s.search(file, line)
	if i < len(s.items) && s.items[i].File == file && s.items[i].Line == line {
		return i
	}
	return -1
}

// Get returns the bookmark on a line.
func (s *Bookmarks) Get(file string, line int) (Bookmark, bool) {
	if i := s.find(norm(file), line); i >= 0 {
		return s.items[i], true
	}
	return Bookmark{}, false
}

// Has reports whether a line has a bookmark.
func (s *Bookmarks) Has(file string, line int) bool { return s.find(norm(file), line) >= 0 }

func (s *Bookmarks) insert(b Bookmark) {
	i := s.search(b.File, b.Line)
	s.items = append(s.items, Bookmark{})
	copy(s.items[i+1:], s.items[i:])
	s.items[i] = b
}

func validBookmark(file string, line int) bool {
	return file != "" && line >= 1 && line <= maxBookmarkLine && len(file) <= 4096
}

// Toggle adds an unnamed bookmark on the line or removes the one that is
// there. on says whether there is one now; ok is false when nothing could be
// added (the set is full or the place is invalid).
func (s *Bookmarks) Toggle(file string, line int) (on, ok bool) {
	file = norm(file)
	if i := s.find(file, line); i >= 0 {
		s.items = append(s.items[:i], s.items[i+1:]...)
		s.seq++
		return false, true
	}
	if !validBookmark(file, line) || len(s.items) >= MaxBookmarks {
		return false, false
	}
	s.insert(Bookmark{File: file, Line: line})
	s.seq++
	return true, true
}

// Set puts a bookmark with a name on the line: a new one, or the name of the
// one that is there. added says a new one was made; ok is false when nothing
// could be done (the set is full or the place is invalid).
func (s *Bookmarks) Set(file string, line int, name string) (added, ok bool) {
	file, name = norm(file), CleanBookmarkName(name)
	if i := s.find(file, line); i >= 0 {
		if s.items[i].Name != name {
			s.items[i].Name = name
			s.seq++
		}
		return false, true
	}
	if !validBookmark(file, line) || len(s.items) >= MaxBookmarks {
		return false, false
	}
	s.insert(Bookmark{File: file, Line: line, Name: name})
	s.seq++
	return true, true
}

// Rename gives the bookmark on a line a name ("" removes the name). It
// reports whether there is a bookmark.
func (s *Bookmarks) Rename(file string, line int, name string) bool {
	i := s.find(norm(file), line)
	if i < 0 {
		return false
	}
	if name = CleanBookmarkName(name); s.items[i].Name != name {
		s.items[i].Name = name
		s.seq++
	}
	return true
}

// Remove deletes the bookmark on a line and returns it.
func (s *Bookmarks) Remove(file string, line int) (Bookmark, bool) {
	i := s.find(norm(file), line)
	if i < 0 {
		return Bookmark{}, false
	}
	b := s.items[i]
	s.items = append(s.items[:i], s.items[i+1:]...)
	s.seq++
	return b, true
}

// Clear deletes every bookmark and returns them, for an Undo.
func (s *Bookmarks) Clear() []Bookmark {
	old := s.items
	s.items = nil
	if len(old) > 0 {
		s.seq++
	}
	return old
}

// Add puts bookmarks back (an Undo). A place that has a bookmark already
// keeps it. It returns how many were added.
func (s *Bookmarks) Add(list []Bookmark) int {
	n := 0
	for _, b := range list {
		b.File = norm(b.File)
		if !validBookmark(b.File, b.Line) || len(s.items) >= MaxBookmarks || s.find(b.File, b.Line) >= 0 {
			continue
		}
		b.Name = CleanBookmarkName(b.Name)
		s.insert(b)
		n++
	}
	if n > 0 {
		s.seq++
	}
	return n
}

// Next returns the bookmark after (file, line) in file and line order, going
// round from the last to the first (dir > 0), or the one before it, going
// round from the first to the last (dir < 0). The place need not have a
// bookmark. ok is false when there are none.
func (s *Bookmarks) Next(file string, line, dir int) (Bookmark, bool) {
	n := len(s.items)
	if n == 0 {
		return Bookmark{}, false
	}
	file = norm(file)
	if dir >= 0 {
		i := s.search(file, line)
		if i < n && s.items[i].File == file && s.items[i].Line == line {
			i++
		}
		return s.items[i%n], true
	}
	i := s.search(file, line) - 1 // the last one before the place
	return s.items[(i+n)%n], true
}

// Shift moves the bookmarks of a file after an edit of its text, so that they
// stay on the lines they were set on (see [ShiftedLine]). A bookmark on a line
// that the edit deleted is dropped; the number dropped is returned.
func (s *Bookmarks) Shift(file string, e buffer.Edit) (dropped int) {
	return len(s.ShiftDropped(file, e))
}

// ShiftDropped is Shift that returns the bookmarks it dropped, with the lines
// they had before the edit, for an undo to put back (see Add).
func (s *Bookmarks) ShiftDropped(file string, e buffer.Edit) (dropped []Bookmark) {
	file = norm(file)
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
			dropped = append(dropped, b)
			continue
		}
		if to != b.Line {
			b.Line = to
			changed = true
		}
		out = append(out, b)
	}
	for i := len(out); i < len(s.items); i++ {
		s.items[i] = Bookmark{}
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

// Export returns what is kept in the session: the bookmarks of the project,
// not those of files outside it.
func (s *Bookmarks) Export() []BookmarkState {
	var out []BookmarkState
	for _, b := range s.items {
		if !IsAbsBookmarkFile(b.File) && len(out) < MaxBookmarks {
			out = append(out, BookmarkState{File: b.File, Line: b.Line, Name: b.Name})
		}
	}
	return out
}

// Restore replaces the bookmarks of the project with saved ones (nil clears
// them). The session only ones, of files outside the project, stay.
func (s *Bookmarks) Restore(saved []BookmarkState) {
	keep := s.items[:0]
	for _, b := range s.items {
		if IsAbsBookmarkFile(b.File) {
			keep = append(keep, b)
		}
	}
	for i := len(keep); i < len(s.items); i++ {
		s.items[i] = Bookmark{}
	}
	s.items = keep
	s.seq++
	for _, st := range cleanBookmarks(saved) {
		if len(s.items) >= MaxBookmarks || s.find(st.File, st.Line) >= 0 {
			continue
		}
		s.insert(Bookmark{File: st.File, Line: st.Line, Name: st.Name})
	}
}

// cleanBookmarks keeps the valid saved bookmarks: a relative path that stays
// inside the project, a positive line, a name of a sane length, and at most
// MaxBookmarks of them.
func cleanBookmarks(in []BookmarkState) []BookmarkState {
	var out []BookmarkState
	for _, b := range in {
		if len(out) >= MaxBookmarks {
			break
		}
		f := strings.ReplaceAll(b.File, `\`, "/")
		if f == "" || len(f) > 4096 || !utf8.ValidString(f) || b.Line < 1 || b.Line > maxBookmarkLine || IsAbsBookmarkFile(f) {
			continue
		}
		escapes := false
		for _, el := range strings.Split(f, "/") {
			if el == ".." {
				escapes = true
			}
		}
		if escapes {
			continue
		}
		b.File, b.Name = f, CleanBookmarkName(b.Name)
		out = append(out, b)
	}
	return out
}

// MoveFiles follows a rename or a move: the bookmarks of the file from, or of
// a file under the folder from, go to the same place under to. Both are keys
// in the form of Bookmark.File. It returns how many moved.
func (s *Bookmarks) MoveFiles(from, to string) int {
	from, to = strings.TrimSuffix(norm(from), "/"), strings.TrimSuffix(norm(to), "/")
	if from == "" || to == "" || from == to {
		return 0
	}
	n := 0
	for i, b := range s.items {
		switch {
		case b.File == from:
			s.items[i].File = to
		case strings.HasPrefix(b.File, from+"/"):
			s.items[i].File = to + b.File[len(from):]
		default:
			continue
		}
		n++
	}
	if n > 0 {
		sort.SliceStable(s.items, func(i, j int) bool {
			a, b := s.items[i], s.items[j]
			return a.File < b.File || a.File == b.File && a.Line < b.Line
		})
		s.seq++
	}
	return n
}
