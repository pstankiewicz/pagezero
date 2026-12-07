package snapshot

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	tick := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { tick = tick.Add(time.Second); return tick })
	return s, root
}

// save plays what a debugger session does: reserve, let "VICE" write the
// file, commit.
func save(t *testing.T, s *Store, name, note string) Entry {
	t.Helper()
	p, err := s.Begin(name, note, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.Path, []byte("VICE Snapshot File\x1a"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := s.Commit(p)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSaveListRenameNoteDelete(t *testing.T) {
	s, root := newStore(t)
	if l, err := s.List(); err != nil || len(l) != 0 {
		t.Fatalf("empty store: %v %v", l, err)
	}
	if _, err := s.Latest(); err != ErrNotFound {
		t.Fatalf("Latest of nothing: %v", err)
	}
	a := save(t, s, "before the bug", "level 3")
	b := save(t, s, "", "")
	if b.Name != "2026-12-06 10:00:02" {
		t.Errorf("default name %q", b.Name)
	}
	l, err := s.List()
	if err != nil || len(l) != 2 || l[0].ID != b.ID || l[1].ID != a.ID {
		t.Fatalf("list %+v %v", l, err)
	}
	if l[1].Name != "before the bug" || l[1].Note != "level 3" || l[1].Target != "main" || l[1].Size == 0 {
		t.Errorf("entry %+v", l[1])
	}
	if latest, _ := s.Latest(); latest.ID != b.ID {
		t.Errorf("latest %q", latest.ID)
	}
	if err := s.Rename(a.ID, "  after\nthe bug "); err != nil {
		t.Fatal(err)
	}
	if err := s.SetNote(a.ID, "x"); err != nil {
		t.Fatal(err)
	}
	l, _ = s.List()
	if l[1].Name != "after the bug" || l[1].Note != "x" {
		t.Errorf("after rename %+v", l[1])
	}
	if err := s.Rename(a.ID, "  "); err == nil {
		t.Error("empty name accepted")
	}
	if err := s.Rename("nope", "x"); err != ErrNotFound {
		t.Errorf("rename unknown: %v", err)
	}
	// The folder keeps itself out of git.
	gi, err := os.ReadFile(filepath.Join(root, ".pagezero", "snapshots", ".gitignore"))
	if err != nil || !strings.Contains(string(gi), "\n*\n") {
		t.Errorf("gitignore %q %v", gi, err)
	}
	p, err := s.Path(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("file still there: %v", err)
	}
	if err := s.Delete(a.ID); err != ErrNotFound {
		t.Errorf("second delete: %v", err)
	}
	if l, _ = s.List(); len(l) != 1 {
		t.Errorf("list after delete %+v", l)
	}
}

func TestSameSecondGetsOwnFile(t *testing.T) {
	s, _ := newStore(t)
	s.SetClock(func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) })
	a, b := save(t, s, "a", ""), save(t, s, "b", "")
	if a.ID == b.ID {
		t.Fatalf("same ID %q", a.ID)
	}
}

func TestIDsFromTheIndexCannotEscape(t *testing.T) {
	s, root := newStore(t)
	save(t, s, "ok", "")
	outside := filepath.Join(filepath.Dir(root), "secret.vsf")
	os.WriteFile(outside, []byte("x"), 0o600)
	defer os.Remove(outside)
	idx := `{"version":1,"entries":[
	 {"id":"../../secret","name":"evil","created":9},
	 {"id":"..\\x","name":"evil","created":9},
	 {"id":"A","name":"upper","created":9},
	 {"id":"","name":"empty","created":9}]}`
	if err := os.WriteFile(filepath.Join(root, ".pagezero", "snapshots", "index.json"), []byte(idx), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := s.List()
	if err != nil || len(l) != 0 {
		t.Fatalf("list %+v %v", l, err)
	}
	for _, id := range []string{"../../secret", "..\\x", "", "a/b", strings.Repeat("a", 41)} {
		if _, err := s.Path(id); err != ErrNotFound {
			t.Errorf("Path(%q): %v", id, err)
		}
		if err := s.Delete(id); err != ErrNotFound {
			t.Errorf("Delete(%q): %v", id, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("a file outside the project was touched: %v", err)
	}
}

func TestDamagedAndHugeIndex(t *testing.T) {
	s, root := newStore(t)
	save(t, s, "ok", "")
	idx := filepath.Join(root, ".pagezero", "snapshots", "index.json")
	os.WriteFile(idx, []byte("{not json"), 0o600)
	if _, err := s.List(); err == nil {
		t.Error("damaged index accepted")
	}
	os.WriteFile(idx, []byte(strings.Repeat(" ", maxIndex+10)), 0o600)
	if _, err := s.List(); err == nil {
		t.Error("huge index accepted")
	}
}

func TestLimits(t *testing.T) {
	s, _ := newStore(t)
	long := strings.Repeat("é", 500)
	e := save(t, s, long, strings.Repeat("n", 5000))
	if n := len([]rune(e.Name)); n != MaxName {
		t.Errorf("name of %d runes", n)
	}
	if len(e.Note) != MaxNote {
		t.Errorf("note of %d bytes", len(e.Note))
	}
	for i := 1; i < MaxEntries; i++ {
		save(t, s, "n", "")
	}
	if _, err := s.Begin("one too many", "", ""); err != ErrFull {
		t.Errorf("Begin on a full store: %v", err)
	}
}

func TestAbortRemovesTheFile(t *testing.T) {
	s, _ := newStore(t)
	p, err := s.Begin("x", "", "")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p.Path, []byte("partial"), 0o600)
	s.Abort(p)
	if _, err := os.Stat(p.Path); !os.IsNotExist(err) {
		t.Errorf("file left: %v", err)
	}
	if l, _ := s.List(); len(l) != 0 {
		t.Errorf("aborted snapshot listed: %+v", l)
	}
	// An empty file from VICE is refused.
	p, _ = s.Begin("y", "", "")
	os.WriteFile(p.Path, nil, 0o600)
	if _, err := s.Commit(p); err == nil {
		t.Error("empty snapshot committed")
	}
	// No file at all too.
	p, _ = s.Begin("z", "", "")
	if _, err := s.Commit(p); err == nil {
		t.Error("missing snapshot committed")
	}
}

func TestSymlinkedFolderOutsideTheProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	s, root := newStore(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".pagezero")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin("x", "", ""); err != ErrOutside {
		t.Fatalf("Begin through a link out of the project: %v", err)
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Errorf("files written outside: %v", ents)
	}
}

func TestOpenNeedsAbsolutePath(t *testing.T) {
	if _, err := Open("rel/path"); err == nil {
		t.Error("relative root accepted")
	}
	if _, err := Open(""); err == nil {
		t.Error("empty root accepted")
	}
}
