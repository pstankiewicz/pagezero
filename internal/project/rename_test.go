package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const renameToml = `name = "r"

[[targets]]
name = "main"
sources = [
  "src/main.asm", # entry
  'src/lib/util.asm',
]
include_dirs = ["src/lib"]
output = "build/main.prg"

[[music]]
file = "music/a.sid"
song = "music/a.sng"
tracker = "goattracker"

[[targets]]
name = "disk"
language = "disk"
output = "build/disk.d64"
files = [
  { path = "data/x.bin" }, # keep
  { name = "data/x.bin", path = 'data/y.bin' },
]
`

func TestRenamePaths(t *testing.T) {
	root := writeProjectFile(t, renameToml)
	n, err := RenamePaths(root, "src/main.asm", "src/start.asm")
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	n, err = RenamePaths(root, "src/lib", "src/libs")
	if err != nil || n != 2 {
		t.Fatalf("folder n=%d err=%v", n, err)
	}
	if n, _ := RenamePaths(root, "music/a.sid", "music/b.sid"); n != 1 {
		t.Fatalf("music n=%d", n)
	}
	if n, _ := RenamePaths(root, "data", "assets"); n != 2 {
		t.Fatalf("data n=%d", n)
	}
	if n, _ := RenamePaths(root, "src/lib", "x"); n != 0 { // a name that is only a prefix of another
		t.Fatalf("stale n=%d", n)
	}
	data, _ := os.ReadFile(filepath.Join(root, FileName))
	s := string(data)
	for _, w := range []string{`"src/start.asm", # entry`, `'src/libs/util.asm'`, `["src/libs"]`, `"music/b.sid"`, `"music/a.sng"`, `"assets/x.bin" }, # keep`, `name = "data/x.bin", path = 'assets/y.bin'`} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %s in\n%s", w, s)
		}
	}
	// Undo
	if n, _ := RenamePaths(root, "src/start.asm", "src/main.asm"); n != 1 {
		t.Fatalf("undo n=%d", n)
	}
	// A name that is a prefix only is not a folder match.
	if n, _ := RenamePaths(root, "src/ma", "src/zz"); n != 0 {
		t.Fatalf("prefix n=%d", n)
	}
}

func TestRenamePathsRefusesInvalidResult(t *testing.T) {
	root := writeProjectFile(t, renameToml)
	before, _ := os.ReadFile(filepath.Join(root, FileName))
	if _, err := RenamePaths(root, "src/main.asm", "../out.asm"); err == nil {
		t.Fatal("escape accepted")
	}
	after, _ := os.ReadFile(filepath.Join(root, FileName))
	if string(before) != string(after) {
		t.Fatal("file changed")
	}
}

func TestRenamePathsLoaderPart(t *testing.T) {
	root := writeProjectFile(t, loaderBase+`loader = "spindle"
parts = [
  { target = "intro" },
  { file = "data/a.bin", load = 4096 },
]
`)
	if n, err := RenamePaths(root, "data", "res"); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Targets[len(p.Targets)-1].Parts[1].File; got != "res/a.bin" {
		t.Fatalf("part file %q", got)
	}
}
