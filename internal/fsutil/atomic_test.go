package fsutil

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeString(s string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	}
}

func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		if strings.Contains(e.Name(), ".pagezero-") {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestWriteAtomicKeepsHardLink(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.asm")
	b := filepath.Join(dir, "b.asm")
	if err := os.WriteFile(a, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	if err := WriteAtomic(a, 0o644, writeString("new text")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{a, b} {
		got, err := os.ReadFile(p)
		if err != nil || string(got) != "new text" {
			t.Fatalf("%s = %q, %v; want the new text through both names", p, got, err)
		}
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Fatalf("temporary files left: %v", l)
	}
}

func TestWriteAtomicHardLinkKeepsOldTextWhenFillFails(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.asm")
	b := filepath.Join(dir, "b.asm")
	os.WriteFile(a, []byte("old"), 0o644)
	if err := os.Link(a, b); err != nil {
		t.Skipf("no hard links here: %v", err)
	}
	err := WriteAtomic(a, 0o644, func(w io.Writer) error {
		io.WriteString(w, "part")
		return io.ErrClosedPipe
	})
	if err == nil {
		t.Fatal("want the fill error")
	}
	if got, _ := os.ReadFile(b); string(got) != "old" {
		t.Fatalf("other link = %q, want the old text", got)
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Fatalf("temporary files left: %v", l)
	}
}

func TestWriteAtomicSingleLinkStillRenames(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.asm")
	os.WriteFile(a, []byte("old"), 0o600)
	before, _ := os.Stat(a)
	if err := WriteAtomic(a, 0o644, writeString("new")); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(a)
	if got, _ := os.ReadFile(a); string(got) != "new" {
		t.Fatalf("got %q", got)
	}
	if before.Mode().Perm() != after.Mode().Perm() {
		t.Fatalf("mode %v -> %v", before.Mode(), after.Mode())
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Fatalf("temporary files left: %v", l)
	}
}

func TestRewriteInPlaceRestoresOnFailure(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.asm")
	os.WriteFile(a, []byte("old"), 0o644)
	// The source file is missing, so the rewrite fails before it touches a.
	err := rewriteInPlace(a, filepath.Join(dir, "missing"), dir, 0o644)
	if err == nil {
		t.Fatal("want an error")
	}
	if got, _ := os.ReadFile(a); string(got) != "old" {
		t.Fatalf("got %q, want the old text", got)
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Fatalf("backup left: %v", l)
	}
}

func TestWriteSetFailureLeavesTheOldSet(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.bin"), filepath.Join(dir, "b.bin")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := WriteSet([]SetFile{
		{Path: a, Data: []byte("new")},
		{Path: filepath.Join(dir, "missing", "c.bin"), Data: []byte("new")}, // fails
		{Path: b, Data: []byte("new")},
	}, 0o644)
	if err == nil {
		t.Fatal("a write below a missing folder succeeded")
	}
	for _, p := range []string{a, b} {
		if got, _ := os.ReadFile(p); string(got) != "old" {
			t.Errorf("%s = %q, want the old text", filepath.Base(p), got)
		}
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Errorf("leftovers: %v", l)
	}
	if err := WriteSet([]SetFile{{Path: a, Data: []byte("new")}, {Path: b, Data: []byte("new2")}}, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(b); string(got) != "new2" {
		t.Errorf("b = %q", got)
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Errorf("leftovers after success: %v", l)
	}
}

func TestWriteSetRollsBackWhenARenameFails(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	c := filepath.Join(dir, "c.txt") // new file
	d := filepath.Join(dir, "d.txt")
	for _, p := range []string{a, b, d} {
		if err := os.WriteFile(p, []byte("old "+filepath.Base(p)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	real := renameFile
	defer func() { renameFile = real }()
	renameFile = func(from, to string) error {
		if to == d {
			return os.ErrPermission
		}
		return real(from, to)
	}
	err := WriteSet([]SetFile{{a, []byte("new a")}, {b, []byte("new b")}, {c, []byte("new c")}, {d, []byte("new d")}}, 0o644)
	if err == nil {
		t.Fatal("no error")
	}
	for _, p := range []string{a, b, d} {
		if got, _ := os.ReadFile(p); string(got) != "old "+filepath.Base(p) {
			t.Errorf("%s = %q, want the old text", filepath.Base(p), got)
		}
	}
	if _, err := os.Stat(c); err == nil {
		t.Error("new file c was left behind")
	}
	if l := leftovers(t, dir); len(l) != 0 {
		t.Errorf("temporary files left: %v", l)
	}
}
