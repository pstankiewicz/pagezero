package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweepExampleTemps(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	mk := func(name string, age time.Time) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "f"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, age, age); err != nil {
			t.Fatal(err)
		}
		return p
	}
	oldEx := mk("pagezero-example-hello-123456", old)
	newEx := mk("pagezero-example-hello-654321", time.Now())
	noDigits := mk("pagezero-example-hello-abc", old)
	chosen := mk("pagezero-example-hello", old)
	other := mk("pagezero-other-1", old)
	plain := mk("pagezero-example-", old)
	if n := sweepExampleTemps(dir, 24*time.Hour, time.Now()); n != 1 {
		t.Errorf("removed %d", n)
	}
	if _, err := os.Stat(oldEx); err == nil {
		t.Error("old example temp stays")
	}
	for _, p := range []string{newEx, noDigits, chosen, other, plain} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed", filepath.Base(p))
		}
	}
}

func TestExDropTempsKeepsOpenProject(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	s := &state{}
	s.exw.tmps = []string{a, b}
	s.exDropTemps()
	if _, err := os.Stat(a); err == nil {
		t.Error("first temp stays")
	}
	if len(s.exw.tmps) != 0 {
		t.Errorf("left %v", s.exw.tmps)
	}
}
