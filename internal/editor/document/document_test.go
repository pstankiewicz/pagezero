package document

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/editor/buffer"
)

func TestOpenEditSaveKeepsCRLF(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "GAME.BAS")
	if err := os.WriteFile(p, []byte("10 print \"hi\"\r\n20 goto 10\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if d.Lang.ID != "basic" || d.HL == nil {
		t.Fatalf("language %q", d.Lang.ID)
	}
	at := d.Buf.LineEnd(1)
	if _, err := d.Buf.Edit(at, at, []byte("\n30 end"), buffer.Other); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := "10 print \"hi\"\r\n20 goto 10\r\n30 end\r\n"; string(got) != want {
		t.Errorf("saved %q, want %q", got, want)
	}
	if d.Buf.Modified() {
		t.Error("modified after save")
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Errorf("mode %v, want 0600", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

func TestOpenRejects(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Error("opened a directory")
	}
	if _, err := Open(filepath.Join(t.TempDir(), "missing.asm")); err == nil {
		t.Error("opened a missing file")
	}
}
