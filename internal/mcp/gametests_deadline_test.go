package mcp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGameTestDeadlineScalesWithFrames(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, src string) string {
		rel := "tests/" + name + ".gametest.toml"
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return rel
	}
	short := write("short", "frames = 100\n")
	long := write("long", "max_frames = 110000\nframes = 110000\n")
	huge := write("huge", "max_frames = 216000\nframes = 216000\n")
	if d := gameTestDeadline(root, []string{short}, 1<<20); d != gameTestLimit {
		t.Errorf("short %v", d)
	}
	if d, want := gameTestDeadline(root, []string{long}, 1<<20), gameTestLimit+50000*gameTestPerFrame; d != want {
		t.Errorf("long %v, want %v", d, want)
	}
	if d := gameTestDeadline(root, []string{huge, huge, huge, huge, huge}, 1<<20); d != time.Hour {
		t.Errorf("ceiling %v", d)
	}
}
