package crashlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanExitRemovesAnEmptyLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pz")
	done := Install(dir)
	p := filepath.Join(dir, Name)
	if _, err := os.Stat(p); err != nil {
		t.Fatal("not created:", err)
	}
	done()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("empty log kept: %v", err)
	}
}

func TestOldTraceIsKeptAndHugeLogIsStartedAfresh(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, Name)
	if err := os.WriteFile(p, []byte("old trace\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	Install(dir)()
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), "old trace") {
		t.Errorf("trace lost: %q", b)
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("x", MaxSize+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	Install(dir)()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("huge log kept: %v", err)
	}
}

func TestInstallWithoutAFolderIsHarmless(t *testing.T) {
	Install("")()
}
