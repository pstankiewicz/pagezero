package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/ide"
)

// R65E-P5: a session file that does not load is kept aside and the window
// says so, instead of the next save overwriting it unseen.
func TestSessionUnreadableIsKeptAndShown(t *testing.T) {
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	if err := os.WriteFile(cfg.SessionPath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newHarnessOpts(t, Options{Config: cfg})
	if h.s.toastByKey("session-unreadable") == nil {
		t.Fatal("no message")
	}
	if data, err := os.ReadFile(filepath.Join(cfg.Dir, "session-damaged.json")); err != nil || string(data) != "{not json" {
		t.Fatalf("not kept: %q %v", data, err)
	}
}

// R67A-R3: a second damaged session does not replace the first copy; the
// number of copies is bounded and the oldest goes first.
func TestDamagedSessionCopiesAreNumberedAndBounded(t *testing.T) {
	dir := t.TempDir()
	var names []string
	for i := 0; i < maxDamagedSessions; i++ {
		p := damagedSessionName(dir)
		if err := os.WriteFile(p, []byte{byte('a' + i)}, 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(time.Duration(i-10) * time.Hour)
		_ = os.Chtimes(p, old, old)
		names = append(names, p)
	}
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			t.Fatalf("name %s used twice", n)
		}
		seen[n] = true
	}
	if filepath.Base(names[0]) != "session-damaged.json" {
		t.Errorf("first copy %s", names[0])
	}
	if got := damagedSessionName(dir); got != names[0] {
		t.Errorf("all taken: want the oldest %s replaced, got %s", names[0], got)
	}
}
