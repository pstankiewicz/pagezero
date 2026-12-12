package ide

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/project"
)

func touchFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("nop\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGuessMainSource(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  string
		err   error
	}{
		{"none", []string{"notes.txt"}, "", ErrNoMainSource},
		{"single", []string{"game.asm", "notes.txt"}, "game.asm", nil},
		{"main wins", []string{"a.asm", "main.asm", "b.asm"}, "main.asm", nil},
		{"src folder", []string{"src/hello.bas"}, "src/hello.bas", nil},
		{"root before src", []string{"x.asm", "src/y.asm"}, "x.asm", nil},
		{"ambiguous", []string{"a.asm", "b.asm"}, "", ErrAmbiguousSource},
		{"main twice", []string{"main.asm", "main.bas"}, "", ErrAmbiguousSource},
	}
	for _, c := range cases {
		dir := t.TempDir()
		touchFiles(t, dir, c.files...)
		got, err := GuessMainSource(dir)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: got %q, %v", c.name, got, err)
		}
	}
	dir := filepath.Join(t.TempDir(), "demo")
	touchFiles(t, dir, "a.asm", "demo.asm")
	if got, _ := GuessMainSource(dir); got != "demo.asm" {
		t.Errorf("folder name: %q", got)
	}
}

func TestWriteDefaultProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Game")
	touchFiles(t, dir, "src/main.asm")
	src, err := WriteDefaultProject(dir)
	if err != nil || src != "src/main.asm" {
		t.Fatalf("got %q, %v", src, err)
	}
	ws := Discover(dir)
	if ws.Project == nil || ws.Err != nil || len(ws.Project.Targets) != 1 || ws.Project.Targets[0].Sources[0] != "src/main.asm" {
		t.Fatalf("workspace %+v", ws)
	}
	b, _ := os.ReadFile(filepath.Join(dir, project.FileName))
	if _, err := WriteDefaultProject(dir); err == nil {
		t.Fatal("replaced an existing pagezero.toml")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, project.FileName)); string(got) != string(b) {
		t.Fatal("existing file changed")
	}
}
