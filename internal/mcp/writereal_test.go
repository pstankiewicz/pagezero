package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileRefusesLinksToGitAndPrograms(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	gitDir := filepath.Join(r.root, ".git", "hooks")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.root, "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	mk := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(r.root, name)); err != nil {
			t.Skip("no symbolic links:", err)
		}
	}
	mk(filepath.Join(".git", "hooks"), "hk")
	mk(filepath.Join(".git", "config"), "cfg.txt")
	mk("run.sh", "notes.txt")
	mk("missing.txt", "dangling.txt")
	mk(".git", "gitlink")

	for _, p := range []string{"hk/pre-commit", "cfg.txt", "notes.txt", "dangling.txt", "gitlink/config", "gitlink/new/x.txt"} {
		if _, isErr, _ := r.tool("write_file", map[string]any{"path": p, "content": "x"}); !isErr {
			t.Errorf("write_file %q was allowed", p)
		}
	}
	if _, err := os.Stat(filepath.Join(gitDir, "pre-commit")); err == nil {
		t.Error("a git hook was written")
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "run.sh")); string(b) != "#!/bin/sh\n" {
		t.Errorf("run.sh changed: %q", b)
	}
	if _, err := os.Stat(filepath.Join(r.root, "missing.txt")); err == nil {
		t.Error("the target of a dangling link was created")
	}
}

func TestWriteFilePlainStillWorks(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	r.ok("write_file", map[string]any{"path": "src/new/a.asm", "content": "nop\n"})
	if b, _ := os.ReadFile(filepath.Join(r.root, "src", "new", "a.asm")); string(b) != "nop\n" {
		t.Errorf("content %q", b)
	}
}

func TestWriteFileLinkInsideProjectAllowed(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if err := os.WriteFile(filepath.Join(r.root, "a.asm"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.asm", filepath.Join(r.root, "soft.asm")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	r.ok("write_file", map[string]any{"path": "soft.asm", "content": "new\n"})
}

func TestGitShortName(t *testing.T) {
	old := shortNames
	defer func() { shortNames = old }()
	shortNames = true
	for _, p := range []string{"GIT~1/config", "src/git~2/x", "sub/Git~12", ".GIT/x"} {
		if checkWritable(p) == "" {
			t.Errorf("%q was allowed", p)
		}
	}
	for _, p := range []string{"git~/x", "git~a/x", "gitx/x", "git/x", "src/a.asm"} {
		if checkWritable(p) != "" {
			t.Errorf("%q was refused", p)
		}
	}
	shortNames = false
	if checkWritable("GIT~1/config") != "" {
		t.Error("short name refused off Windows")
	}
}
