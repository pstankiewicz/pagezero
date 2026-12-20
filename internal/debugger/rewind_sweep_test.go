package debugger

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweepRewindTemps(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	mk := func(name string, files ...string) string {
		p := filepath.Join(dir, name)
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(p, f), []byte{1}, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	age := func(p string) {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	stale := mk("pagezero-rewind-123456", "rw000001.vsf", "rw1234567.vsf")
	age(stale)
	fresh := mk("pagezero-rewind-222")
	empty := mk("pagezero-rewind-333")
	age(empty)
	foreign := mk("pagezero-rewind-444", "rw000001.vsf", "notes.txt")
	age(foreign)
	badName := mk("pagezero-rewind-12x", "rw000001.vsf")
	age(badName)
	other := mk("pagezero-example-1", "rw000001.vsf")
	age(other)
	// A link with the pattern's name to an old folder full of snapshots:
	// neither the link nor its target goes.
	target := filepath.Join(t.TempDir(), "keep")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(target, "rw000001.vsf"), []byte{1}, 0o600)
	age(target)
	link := filepath.Join(dir, "pagezero-rewind-555")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	file := filepath.Join(dir, "pagezero-rewind-666")
	os.WriteFile(file, []byte{1}, 0o600)
	age(file)

	if n := sweepRewindTemps(dir, 24*time.Hour, time.Now()); n != 2 {
		t.Fatalf("removed %d, want 2", n)
	}
	for _, gone := range []string{stale, empty} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s left: %v", filepath.Base(gone), err)
		}
	}
	for _, kept := range []string{fresh, foreign, badName, other, link, file, filepath.Join(target, "rw000001.vsf")} {
		if _, err := os.Lstat(kept); err != nil {
			t.Fatalf("%s removed: %v", kept, err)
		}
	}
}

// The first folder a timeline makes in a parent sweeps the parent first, and
// a normal close removes the timeline's own folder.
func TestTimelineSweepsAndRemovesItsFolder(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "pagezero-rewind-42")
	os.Mkdir(stale, 0o700)
	os.WriteFile(filepath.Join(stale, "rw000007.vsf"), []byte{1}, 0o600)
	old := time.Now().Add(-48 * time.Hour)
	os.Chtimes(stale, old, old)

	tl := newTimeline(dir, 0)
	_, path, err := tl.newPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Fatalf("leftover not swept: %v", err)
	}
	if err := os.WriteFile(path, []byte{1}, 0o600); err != nil {
		t.Fatal(err)
	}
	tl.add(&RewindEntry{ID: 1, K: 1, Kind: RewindStop, Size: 1, path: path}, 1)
	own := tl.dir
	tl.close()
	if _, err := os.Lstat(own); !os.IsNotExist(err) {
		t.Fatalf("own folder left after close: %v", err)
	}
}
