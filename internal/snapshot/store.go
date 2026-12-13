// Package snapshot keeps the VICE snapshots of a project: the files VICE
// writes (".vsf") and an index with a name, a note and the time of each. They
// live in a folder under the project, which is git-ignored by a ".gitignore"
// of its own. The names of the files are made here from a time stamp, never
// from what the user typed, and the folder is checked to be inside the
// project (symbolic links resolved) before anything is written.
package snapshot

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"pagezero/internal/project"
)

// Limits that keep a damaged index or a long session from costing anything.
const (
	// Dir is the folder of the snapshots, relative to the project folder.
	Dir        = ".pagezero/snapshots"
	indexName  = "index.json"
	ext        = ".vsf"
	maxIndex   = 1 << 20
	MaxEntries = 100
	MaxName    = 100 // runes
	MaxNote    = 1000
	version    = 1
)

// Errors of the store.
var (
	ErrNotFound = errors.New("snapshot: no such snapshot")
	ErrFull     = errors.New("snapshot: too many snapshots, delete some")
	ErrOutside  = errors.New("snapshot: the snapshot folder is outside the project")
)

// Entry is one snapshot in the list.
type Entry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Note    string `json:"note,omitempty"`
	Created int64  `json:"created"`          // Unix seconds
	Target  string `json:"target,omitempty"` // the target that was running
	Size    int64  `json:"size,omitempty"`   // bytes of the file
	// Build says which build of the program was running ("" when unknown, as
	// in a snapshot saved by an older version): see ide.BuildStamp.
	Build string `json:"build,omitempty"`
}

// Time returns when the snapshot was saved.
func (e Entry) Time() time.Time { return time.Unix(e.Created, 0) }

type indexFile struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Store is the snapshots of one project folder.
type Store struct {
	root string
	mu   sync.Mutex
	now  func() time.Time
}

// Open returns the store of the project folder root (absolute). It touches
// nothing on disk until something is saved.
func Open(root string) (*Store, error) {
	if root == "" || !filepath.IsAbs(root) {
		return nil, errors.New("snapshot: the project folder must be an absolute path")
	}
	return &Store{root: filepath.Clean(root), now: time.Now}, nil
}

// SetClock replaces the clock; for tests.
func (s *Store) SetClock(now func() time.Time) { s.now = now }

// Root is the project folder.
func (s *Store) Root() string { return s.root }

func (s *Store) dir() string { return filepath.Join(s.root, filepath.FromSlash(Dir)) }

// validID accepts what Begin makes: digits, lower case letters and '-'.
func validID(id string) bool {
	if id == "" || len(id) > 40 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == '-') {
			return false
		}
	}
	return true
}

// CleanName makes a name or note fit: control characters become spaces, the
// ends are trimmed and the text is cut to max runes.
func CleanName(text string, max int) string {
	text = strings.ToValidUTF8(text, "?")
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, text)
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > max {
		text = string([]rune(text)[:max])
	}
	return text
}

// List returns the snapshots, newest first. Entries whose file is gone are
// left out. A missing folder or index is an empty list.
func (s *Store) List() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listLocked()
}

func (s *Store) listLocked() ([]Entry, error) {
	f, err := os.Open(filepath.Join(s.dir(), indexName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxIndex+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxIndex {
		return nil, errors.New("snapshot: the index is too large")
	}
	var idx indexFile
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("snapshot: the index is damaged: %w", err)
	}
	var out []Entry
	seen := map[string]bool{}
	for _, e := range idx.Entries {
		if !validID(e.ID) || seen[e.ID] || len(out) >= MaxEntries {
			continue
		}
		fi, err := os.Stat(s.file(e.ID))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		seen[e.ID] = true
		e.Name = CleanName(e.Name, MaxName)
		e.Note = CleanName(e.Note, MaxNote)
		e.Size = fi.Size()
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out, nil
}

func (s *Store) file(id string) string { return filepath.Join(s.dir(), id+ext) }

func (s *Store) writeIndexLocked(entries []Entry) error {
	data, err := json.MarshalIndent(indexFile{Version: version, Entries: entries}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir(), ".index-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(name)
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(name, filepath.Join(s.dir(), indexName)); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// ensureDir creates the folder and its ".gitignore" and checks that the
// folder is inside the project.
func (s *Store) ensureDir() error {
	parent := filepath.Dir(s.dir())
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if !project.Inside(s.root, parent) { // a link out of the project: write nothing there
		return ErrOutside
	}
	if err := os.MkdirAll(s.dir(), 0o755); err != nil {
		return err
	}
	if !project.Inside(s.root, s.dir()) {
		return ErrOutside
	}
	gi := filepath.Join(s.dir(), ".gitignore")
	if _, err := os.Lstat(gi); errors.Is(err, os.ErrNotExist) {
		// Git ignores the whole folder, this file included.
		return os.WriteFile(gi, []byte("# Snapshots of the emulator are personal and large.\n*\n"), 0o644)
	}
	return nil
}

// Pending is a snapshot that VICE is about to write.
type Pending struct {
	Entry Entry
	Path  string // absolute path for VICE to write
}

// Begin reserves a snapshot: it makes the folder, picks the ID and the file
// path, and returns them. The snapshot is in the list only after Commit; a
// failed save calls Abort. An empty name becomes the date and time.
func (s *Store) Begin(name, note, target string) (Pending, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.listLocked()
	if err != nil {
		return Pending{}, err
	}
	if len(cur) >= MaxEntries {
		return Pending{}, ErrFull
	}
	if err := s.ensureDir(); err != nil {
		return Pending{}, err
	}
	t := s.now()
	base := t.Format("20060102-150405")
	id := base
	for n := 2; ; n++ {
		if _, err := os.Lstat(s.file(id)); errors.Is(err, os.ErrNotExist) {
			break
		}
		if n > 1000 {
			return Pending{}, errors.New("snapshot: cannot find a free file name")
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
	name = CleanName(name, MaxName)
	if name == "" {
		name = t.Format("2006-01-02 15:04:05")
	}
	return Pending{
		Entry: Entry{ID: id, Name: name, Note: CleanName(note, MaxNote), Created: t.Unix(), Target: CleanName(target, MaxName)},
		Path:  s.file(id),
	}, nil
}

// Commit puts a snapshot VICE has written in the list.
func (s *Store) Commit(p Pending) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fi, err := os.Stat(p.Path)
	if err != nil {
		return Entry{}, fmt.Errorf("snapshot: VICE wrote no file: %w", err)
	}
	if fi.Size() == 0 {
		os.Remove(p.Path)
		return Entry{}, errors.New("snapshot: VICE wrote an empty file")
	}
	cur, err := s.listLocked()
	if err != nil {
		return Entry{}, err
	}
	e := p.Entry
	e.Size = fi.Size()
	if err := s.writeIndexLocked(append(cur, e)); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// Abort removes what a failed save left.
func (s *Store) Abort(p Pending) {
	if validID(p.Entry.ID) && p.Path == s.file(p.Entry.ID) {
		os.Remove(p.Path)
	}
}

// Path returns the file of a snapshot, for VICE to read.
func (s *Store) Path(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID(id) {
		return "", ErrNotFound
	}
	cur, err := s.listLocked()
	if err != nil {
		return "", err
	}
	for _, e := range cur {
		if e.ID == id {
			if !project.Inside(s.root, s.file(id)) {
				return "", ErrOutside
			}
			return s.file(id), nil
		}
	}
	return "", ErrNotFound
}

// Latest returns the newest snapshot.
func (s *Store) Latest() (Entry, error) {
	cur, err := s.List()
	if err != nil {
		return Entry{}, err
	}
	if len(cur) == 0 {
		return Entry{}, ErrNotFound
	}
	return cur[0], nil
}

// update changes one entry of the index.
func (s *Store) update(id string, f func(e *Entry)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID(id) {
		return ErrNotFound
	}
	cur, err := s.listLocked()
	if err != nil {
		return err
	}
	for i := range cur {
		if cur[i].ID == id {
			f(&cur[i])
			return s.writeIndexLocked(cur)
		}
	}
	return ErrNotFound
}

// Rename gives a snapshot a new name (an empty one is refused).
func (s *Store) Rename(id, name string) error {
	name = CleanName(name, MaxName)
	if name == "" {
		return errors.New("snapshot: the name is empty")
	}
	return s.update(id, func(e *Entry) { e.Name = name })
}

// SetNote changes the note of a snapshot; it may be empty.
func (s *Store) SetNote(id, note string) error {
	note = CleanName(note, MaxNote)
	return s.update(id, func(e *Entry) { e.Note = note })
}

// Delete removes a snapshot and its file.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID(id) {
		return ErrNotFound
	}
	cur, err := s.listLocked()
	if err != nil {
		return err
	}
	var keep []Entry
	found := false
	for _, e := range cur {
		if e.ID == id {
			found = true
			continue
		}
		keep = append(keep, e)
	}
	if !found {
		return ErrNotFound
	}
	if err := s.writeIndexLocked(keep); err != nil {
		return err
	}
	if err := os.Remove(s.file(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
