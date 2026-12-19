package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A side file that follows a rename is kept in the local history, a link out
// of the project is not followed, and a read-only or failing file is named
// in the status instead of staying stale in silence.
func TestSideFollowHistoryLinkAndReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links and mode bits")
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "t.gametest.toml"), []byte("snapshot = \"gen/start.vsf\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, root := tomlRig(t, tomlMain, map[string]string{
		"src/main.asm":     "nop\n",
		"src/lib/util.asm": "rts\n",
		"gen/start.vsf":    "x",
		"vars.toml":        "out = \"gen/vars\"\n",
	})
	if err := os.Symlink(outside, filepath.Join(root, "tests")); err != nil {
		t.Skip(err)
	}
	if err := os.Chmod(filepath.Join(root, "vars.toml"), 0o444); err != nil {
		t.Fatal(err)
	}
	h.renameInTree(root, "gen", "made")
	s := h.s
	if b, _ := os.ReadFile(filepath.Join(outside, "t.gametest.toml")); !strings.Contains(string(b), "gen/start.vsf") {
		t.Fatalf("file outside the project was rewritten: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "vars.toml")); !strings.Contains(string(b), "gen/vars") {
		t.Fatalf("read-only vars.toml was rewritten: %q", b)
	}
	if !strings.Contains(s.status, "vars.toml") || !strings.Contains(s.status, s.tr.T("side_follow_why_readonly")) {
		t.Fatalf("status %q", s.status)
	}

	// A writable side file is rewritten and its old text is kept.
	vars := filepath.Join(root, "vars.toml")
	if err := os.Chmod(vars, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vars, []byte("out = \"made/vars\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.renameInTree(root, "made", "gen")
	s.settleBg()
	if b, _ := os.ReadFile(vars); !strings.Contains(string(b), "gen/vars") {
		t.Fatalf("vars.toml: %q", b)
	}
	s.histFlush(5 * time.Second)
	found := false
	for _, v := range s.histStore().Versions(s.histKey(vars)) {
		if b, err := s.histStore().Content(s.histKey(vars), v); err == nil && strings.Contains(string(b), "made/vars") {
			found = true
		}
	}
	if !found {
		t.Fatal("old text of vars.toml not in the local history")
	}
}
