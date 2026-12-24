package crashlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ownFile(dir string) string {
	return filepath.Join(dir, fmt.Sprintf("crash-%d.log", os.Getpid()))
}

// The crash output is a file of this process only; a clean exit removes it
// when it is empty and leaves crash.log alone.
func TestCleanExitRemovesAnEmptyLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pz")
	done, crashed := Install(dir)
	if crashed {
		t.Error("a crash reported in a new folder")
	}
	if _, err := os.Stat(ownFile(dir)); err != nil {
		t.Fatal("not created:", err)
	}
	done()
	if _, err := os.Stat(ownFile(dir)); !os.IsNotExist(err) {
		t.Errorf("empty log kept: %v", err)
	}
}

// R65E-P6: a second running copy keeps its own file: a clean exit of one
// never removes the crash output of the other.
func TestTwoCopiesDoNotShareTheCrashOutput(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "crash-999999991.log") // a running copy: empty
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	done, crashed := Install(dir)
	done()
	if crashed {
		t.Error("an empty file of a running copy counted as a crash")
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("the other copy's file was removed: %v", err)
	}
}

// R65E-P6: the trace of a crashed run is merged into crash.log at the next
// start and reported once; an old crash.log is kept, a huge one started
// afresh.
func TestCrashOfAnEarlierRunIsMergedAndReportedOnce(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, Name)
	if err := os.WriteFile(p, []byte("old trace\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "crash-999999992.log"), []byte("fatal error: boom\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done, crashed := Install(dir)
	done()
	if !crashed {
		t.Fatal("the crash of the earlier run was not reported")
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "old trace") || !strings.Contains(string(b), "fatal error: boom") {
		t.Errorf("crash.log %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "crash-999999992.log")); !os.IsNotExist(err) {
		t.Errorf("merged file kept: %v", err)
	}
	done, crashed = Install(dir)
	done()
	if crashed {
		t.Error("the same crash reported twice")
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("x", MaxSize+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "crash-999999993.log"), []byte("fatal error: again\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done, _ = Install(dir)
	done()
	if st, err := os.Stat(p); err != nil || st.Size() > MaxSize {
		t.Errorf("huge log not started afresh: %v %v", st.Size(), err)
	}
}

func TestInstallWithoutAFolderIsHarmless(t *testing.T) {
	done, crashed := Install("")
	done()
	if crashed {
		t.Error("crash without a folder")
	}
}
