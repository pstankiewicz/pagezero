package build

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

func fakeCC65(t *testing.T) toolchain.Programs {
	t.Helper()
	p := fakePrograms(t, "cc65")
	p.CC65, p.Ca65, p.Ld65, p.CC65Home = p.LLVMMOS, p.LLVMMOS, p.LLVMMOS, t.TempDir()
	return p
}

// Ported from test_check_on_save of test_csupport.py (C64 Studio plugin, MIT):
// only the messages in the saved file are kept, and nothing is written next
// to it.
func TestParityCheckC(t *testing.T) {
	progs := fakeCC65(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "main.c")
	if err := os.WriteFile(file, []byte("int main(void) { return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := settings.Default()
	s.Tools.DefaultCompiler = "cc65"
	diags, err := CheckC(context.Background(), file, CheckOptions{Settings: s, Programs: &progs})
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 1 || diags[0].Message != "Constant is long" || diags[0].Severity != toolchain.Warning || diags[0].Line != 5 || diags[0].Tool != "cc65" {
		t.Fatalf("diagnostics %+v", diags)
	}
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "main.c" {
		t.Errorf("the check left %v next to the file", names)
	}
}

func TestCheckCInAProject(t *testing.T) {
	progs := fakeCC65(t)
	p := newProject(t, "[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n", map[string]string{"src/main.c": "int main(void){return 0;}\n"})
	tg, _ := p.Target("main")
	file := filepath.Join(p.Root, "src", "main.c")
	diags, err := CheckC(context.Background(), file, CheckOptions{Project: p, Target: tg, Settings: settings.Default(), Programs: &progs})
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 1 || diags[0].File != "src/main.c" || diags[0].Line != 5 {
		t.Fatalf("diagnostics %+v", diags)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build")); err == nil {
		t.Error("the check made the build folder")
	}
}

// Ported from test_the_check_on_save_without_cc65s_library_folder.
func TestParityCheckCWithoutTheLibraryFolder(t *testing.T) {
	progs := fakeCC65(t)
	progs.CC65Home = ""
	s := settings.Default()
	s.Tools.DefaultCompiler = "cc65"
	file := filepath.Join(t.TempDir(), "main.c")
	_, err := CheckC(context.Background(), file, CheckOptions{Settings: s, Programs: &progs})
	if !errors.Is(err, ErrCompilerMissing) || !strings.Contains(err.Error(), "CC65_HOME") {
		t.Fatalf("error %v", err)
	}
}

func TestCheckCSkipsOtherCompilersAndRelativePaths(t *testing.T) {
	progs := fakeCC65(t)
	progs.Oscar64 = progs.CC65
	s := settings.Default()
	s.Tools.DefaultCompiler = "oscar64"
	file := filepath.Join(t.TempDir(), "main.c")
	if _, err := CheckC(context.Background(), file, CheckOptions{Settings: s, Programs: &progs}); !errors.Is(err, ErrCheckSkipped) {
		t.Errorf("oscar64: %v", err)
	}
	if _, err := CheckC(context.Background(), "main.c", CheckOptions{Settings: s, Programs: &progs}); err == nil {
		t.Error("a relative path was accepted")
	}
}

// Ported from test_real_cc65.py:test_check_on_save; needs cc65.
func TestParityRealCheckC(t *testing.T) {
	needCC65(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "main.c")
	if err := os.WriteFile(file, []byte("int main(void)\n{\n    return nope;\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := settings.Default()
	s.Tools.DefaultCompiler = "cc65"
	diags, err := CheckC(context.Background(), file, CheckOptions{Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) == 0 || diags[0].Line != 3 || diags[0].Severity != toolchain.Error {
		t.Fatalf("diagnostics %+v", diags)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Errorf("the check left files next to the source: %v", ents)
	}
}

// Ported from test_real_cc65.py:test_library_folder_and_headers; needs cc65.
func TestParityRealLibraryFolderAndHeaders(t *testing.T) {
	needCC65(t)
	home := ResolvePrograms(settings.Default()).CC65Home
	if st, err := os.Stat(filepath.Join(home, "include", "c64.h")); err != nil || !st.Mode().IsRegular() {
		t.Errorf("no include/c64.h in %s: %v", home, err)
	}
}
