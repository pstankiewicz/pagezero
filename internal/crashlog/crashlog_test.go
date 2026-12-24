package crashlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ownFile(dir string) string {
	m, _ := filepath.Glob(filepath.Join(dir, fmt.Sprintf("crash-%d-*.log", os.Getpid())))
	if len(m) != 1 {
		return filepath.Join(dir, "none")
	}
	return m[0]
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
	own := ownFile(dir)
	done()
	if _, err := os.Stat(own); !os.IsNotExist(err) {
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

// R67A-R1: the trace of a crashed run whose process id comes back is merged,
// not truncated by this run's own file.
func TestCrashOfARunWithTheSamePidIsMerged(t *testing.T) {
	dir := t.TempDir()
	same := filepath.Join(dir, fmt.Sprintf("crash-%d.log", os.Getpid()))
	if err := os.WriteFile(same, []byte("fatal error: same pid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done, crashed := Install(dir)
	defer done()
	if !crashed {
		t.Fatal("the trace of the run with the same pid was lost")
	}
	b, _ := os.ReadFile(filepath.Join(dir, Name))
	if !strings.Contains(string(b), "same pid") {
		t.Errorf("crash.log %q", b)
	}
}

// R67A-R1: an empty crash file of a killed run is removed once it is old; a
// recent one (a running copy) stays.
func TestOldEmptyCrashFilesAreRemoved(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "crash-999999994.log")
	recent := filepath.Join(dir, "crash-999999995.log")
	for _, p := range []string{old, recent} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-staleAfter - time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	done, crashed := Install(dir)
	done()
	if crashed {
		t.Error("an empty file counted as a crash")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("old empty file kept: %v", err)
	}
	if _, err := os.Stat(recent); err != nil {
		t.Errorf("recent empty file removed: %v", err)
	}
}
