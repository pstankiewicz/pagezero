package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestRealClangdWithCC65Headers checks that the cc65 flag set gives no false
// errors on a program that uses cc65's own headers. Opt-in like TestRealClangd
// (PAGEZERO_CLANGD_TESTS=1); it also needs cc65's data directory, named in
// CC65_HOME or found next to cc65 in PATH.
func TestRealClangdWithCC65Headers(t *testing.T) {
	if os.Getenv("PAGEZERO_CLANGD_TESTS") != "1" {
		t.Skip("set PAGEZERO_CLANGD_TESTS=1 to run against a real clangd")
	}
	prog, err := exec.LookPath("clangd")
	if err != nil {
		t.Skip("clangd not found")
	}
	home := os.Getenv("CC65_HOME")
	if home == "" {
		cc, err := exec.LookPath("cc65")
		if err != nil {
			t.Skip("cc65 not found")
		}
		if real, err := filepath.EvalSymlinks(cc); err == nil {
			cc = real
		}
		home = filepath.Join(filepath.Dir(filepath.Dir(cc)), "share", "cc65")
	}
	if _, err := os.Stat(filepath.Join(home, "include", "c64.h")); err != nil {
		t.Skip("cc65's include folder not found")
	}
	dir := t.TempDir()
	tm := &testMgr{t: t}
	tc := Toolchain{Kind: CC65, CC65Home: home}
	m := NewManager(Config{
		Program: prog, Dir: filepath.Join(dir, "cache"), Root: dir,
		RequestTimeout: 30 * time.Second, Debounce: 20 * time.Millisecond,
		Toolchain: func(string) (Toolchain, bool) { return tc, true },
		Wake:      func() { tm.wakes.Add(1) },
	})
	tm.Manager = m
	defer m.Shutdown()
	path := filepath.Join(dir, "main.c")
	text := "#include <conio.h>\n#include <c64.h>\n#include <peekpoke.h>\n\nstatic unsigned char n;\n\n" +
		"int main(void)\n{\n    bordercolor(COLOR_BLUE);\n    VIC.bordercolor = 1;\n    POKE(0xD020, n);\n" +
		"    cputs(\"hi\");\n    asm(\"nop\");\n    return 0;\n}\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	m.Open(path, text)
	tm.waitFor("clangd ready", func() bool { return m.Status().State == StateReady })
	time.Sleep(3 * time.Second) // let the diagnostics of the first parse arrive
	for _, d := range m.Diagnostics(path) {
		if d.Severity == SevError {
			t.Errorf("false error %d:%d: %s", d.Line, d.Col, d.Message)
		}
	}
}
