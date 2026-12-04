package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRealClangd talks to a real clangd. It is opt-in: set
// PAGEZERO_CLANGD_TESTS=1 (and have clangd in PATH, or name it in
// PAGEZERO_CLANGD).
func TestRealClangd(t *testing.T) {
	if os.Getenv("PAGEZERO_CLANGD_TESTS") != "1" {
		t.Skip("set PAGEZERO_CLANGD_TESTS=1 to run against a real clangd")
	}
	prog := os.Getenv("PAGEZERO_CLANGD")
	if prog == "" {
		var err error
		if prog, err = exec.LookPath("clangd"); err != nil {
			t.Skip("clangd not found")
		}
	}
	dir := t.TempDir()
	tm := &testMgr{t: t}
	m := NewManager(Config{
		Program: prog, Dir: filepath.Join(dir, "cache"), Root: dir,
		RequestTimeout: 20 * time.Second, Debounce: 20 * time.Millisecond,
		Toolchain: func(string) (Toolchain, bool) { return Toolchain{Kind: "host"}, true },
		Wake:      func() { tm.wakes.Add(1) },
	})
	tm.Manager = m
	defer m.Shutdown()

	path := filepath.Join(dir, "main.c")
	text := "#include <stdio.h>\nint main(void) {\n  int é = ;\n  return 0;\n}\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Open(path, text)
	tm.waitFor("clangd ready", func() bool { return m.Status().State == StateReady })
	tm.waitFor("diagnostics", func() bool { return len(m.Diagnostics(path)) > 0 })
	d := m.Diagnostics(path)[0]
	if d.Line != 3 || d.Severity != SevError {
		t.Fatalf("diagnostic %+v", d)
	}

	text = "#include <stdio.h>\nint main(void) {\n  pri\n  return 0;\n}\n"
	m.SetText(path, text)
	off := strings.Index(text, "pri") + 3
	var items []Item
	tm.waitFor("completion", func() bool {
		var err error
		items, err = tm.complete(path, off)
		return err == nil && len(items) > 0
	})
	found := false
	for _, it := range items {
		if it.Insert == "printf" {
			found = true
		}
	}
	if !found {
		t.Fatalf("printf not offered: %+v", items)
	}
}
