package ui

import (
	"os"
	"path/filepath"
	"testing"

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
