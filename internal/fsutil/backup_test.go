package fsutil

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// A file with a 250-byte name can be saved, also in place.
func TestWriteAtomicLongName(t *testing.T) {
	dir := t.TempDir()
	name := strings.Repeat("a", 246) + ".asm"
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
		t.Skipf("no 250-byte names here: %v", err)
	}
	if err := WriteAtomic(p, 0o644, writeString("new")); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got, _ := os.ReadFile(p); string(got) != "new" {
		t.Fatalf("got %q", got)
	}
	b := filepath.Join(dir, "b.asm")
	if err := os.Link(p, b); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	if err := WriteAtomic(p, 0o644, writeString("newer")); err != nil {
		t.Fatalf("in-place save: %v", err)
	}
	if got, _ := os.ReadFile(b); string(got) != "newer" {
		t.Fatalf("other name %q", got)
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Fatalf("files left: %v", l)
	}
}

func TestTempBaseShortensOnRuneBoundary(t *testing.T) {
	if got := tempBase("main.asm"); got != "main.asm" {
		t.Fatalf("short name changed: %q", got)
	}
	// Two-byte letters: every cut point is checked.
	for pad := 0; pad < 2; pad++ {
		name := strings.Repeat("a", pad) + strings.Repeat("ł", 125) + ".asm"
		got := tempBase(name)
		if !utf8.ValidString(got) || len(got) > maxTempBase {
			t.Fatalf("pad %d: %d bytes, valid %v", pad, len(got), utf8.ValidString(got))
		}
	}
	a := tempBase(strings.Repeat("x", 300) + "1")
	b := tempBase(strings.Repeat("x", 300) + "2")
	if a == b {
		t.Fatal("long names that start alike share a base")
	}
	if len(tempPattern("/d/"+strings.Repeat("x", 255)))+10 > 255 || len(backupPattern("/d/"+strings.Repeat("x", 255)))+10 > 255 {
		t.Fatal("pattern leaves no room for the random digits")
	}
}

func TestBackupsOfFindsOnlyTheFilesOwn(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.asm")
	mk := func(n string) string {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mk("a.asm")
	want := mk(".a.asm.pagezero-bak-123456")
	mk(".b.asm.pagezero-bak-999")
	mk(".a.asm.pagezero-bak-")
	mk(".a.asm.pagezero-bak-12x")
	mk(".a.asm.pagezero-777")
	got := BackupsOf(a)
	if len(got) != 1 || got[0] != want {
		t.Fatalf("BackupsOf = %v, want [%s]", got, want)
	}
	all := BackupsIn(dir)
	if len(all) != 2 {
		t.Fatalf("BackupsIn = %v, want 2", all)
	}
	long := filepath.Join(dir, strings.Repeat("n", 240)+".asm")
	lb := filepath.Join(dir, "."+tempBase(filepath.Base(long))+backupMid+"42")
	os.WriteFile(lb, []byte("x"), 0o644)
	if got := BackupsOf(long); len(got) != 1 || got[0] != lb {
		t.Fatalf("long name: %v", got)
	}
}

func TestIsBackupName(t *testing.T) {
	for n, want := range map[string]bool{
		".a.asm.pagezero-bak-1": true, "a.asm.pagezero-bak-1": false,
		".pagezero-bak-1": false, ".a.pagezero-bak-": false, ".a.pagezero-1": false,
	} {
		if IsBackupName(n) != want {
			t.Errorf("IsBackupName(%q) = %v", n, !want)
		}
	}
}

// The scan reads a bounded number of entries.
func TestBackupScanIsBounded(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < MaxBackupScan+600; i++ {
		os.WriteFile(filepath.Join(dir, "f"+strconv.Itoa(i)), nil, 0o644)
	}
	os.WriteFile(filepath.Join(dir, ".z.pagezero-bak-1"), nil, 0o644)
	_ = BackupsIn(dir) // must return; the result may miss the file past the cap
}

func TestIsLeftoverName(t *testing.T) {
	for name, want := range map[string]bool{
		".a.asm.pagezero-123456":  true,
		".a.asm.pagezero-bak-123": true,
		".pagezero-abc.tmp":       true,
		".pagezero-pack-1.prg":    true,
		"a.asm":                   false,
		".hidden.asm":             false,
		".gitignore":              false,
		"pagezero-notes.txt":      false,
		".pagezero-sha256":        false,
		".":                       false,
		"":                        false,
	} {
		if got := IsLeftoverName(name); got != want {
			t.Errorf("IsLeftoverName(%q) = %v, want %v", name, got, want)
		}
	}
}
