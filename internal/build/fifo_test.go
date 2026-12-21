//go:build !windows

package build

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/settings"
)

// B47-B1: a FIFO in the project must not hang a build. Each probe runs in a
// goroutine and has to return within a few seconds.

func mkfifo(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Skip("mkfifo:", err)
	}
}

func returns(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s blocked on a FIFO", what)
	}
}

func TestFIFOStaleVarsFile(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\nassembler = \"zpasm-acme\"\n", map[string]string{
		"a.asm": "nop\n", "vars.toml": "dialects = [\"acme\"]\n" + varsFile})
	mkfifo(t, filepath.Join(p.Root, "build", "gen", "vars.h"))
	returns(t, "RegenerateVars", func() { RegenerateVars(p, settings.Default()) })
}

func TestFIFOVarsToml(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\nassembler = \"zpasm-acme\"\n", map[string]string{
		"a.asm": "nop\n", "vars.toml": varsFile})
	vt := filepath.Join(p.Root, "vars.toml")
	if err := os.Remove(vt); err != nil {
		t.Fatal(err)
	}
	mkfifo(t, vt)
	returns(t, "LoadVars", func() { LoadVars(p, settings.Default()) })
}

func TestFIFOEntrySourceDialect(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"src/main.asm\"]\n", map[string]string{
		"src/main.asm": "nop\n", "vars.toml": varsFile})
	src := filepath.Join(p.Root, "src", "main.asm")
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	mkfifo(t, src)
	returns(t, "LoadVars", func() { LoadVars(p, settings.Default()) })
}

func TestFIFOIncludedSource(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": "nop\n"})
	mkfifo(t, filepath.Join(p.Root, "pipe.asm"))
	returns(t, "ReadFile", func() {
		if _, err := ProjectSource(p).ReadFile("pipe.asm"); err == nil {
			t.Error("no error for a FIFO")
		}
	})
}

func TestFIFODeps(t *testing.T) {
	p := newProject(t, "[[targets]]\nsources = [\"a.asm\"]\n", map[string]string{"a.asm": "nop\n"})
	fifo := filepath.Join(p.Root, "x.jar")
	mkfifo(t, fifo)
	returns(t, "scanDeps", func() { scanDeps(p, []string{filepath.Join(p.Root, "a.asm")}, nil, []string{fifo}) })
	returns(t, "scanDeps root", func() { scanDeps(p, []string{fifo}, nil, nil) })
}

func TestFIFOFileHash(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "out.prg")
	mkfifo(t, fifo)
	returns(t, "fileHash", func() {
		if _, ok := fileHash(fifo); ok {
			t.Error("a FIFO was hashed")
		}
	})
}

func TestFIFODebuginfoReadFile(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "list.txt")
	mkfifo(t, fifo)
	returns(t, "debuginfo.ReadFile", func() {
		if _, err := debuginfo.ReadFile(fifo); err == nil {
			t.Error("no error for a FIFO")
		}
	})
}
