package ide

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pagezero/internal/lsp"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

func TestIsCFile(t *testing.T) {
	for p, want := range map[string]bool{"a.c": true, "a.H": true, "dir/x.h": true, "a.bas": false, "a.cpp": false, "c": false, "a.asm": false} {
		if IsCFile(p) != want {
			t.Errorf("IsCFile(%q) = %v", p, !want)
		}
	}
}

func TestClangdToolchainFollowsTheTarget(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", `name = "demo"
default_profile = "debug"
[[targets]]
name = "game"
language = "c"
compiler = "oscar64"
include_dirs = ["inc"]
sources = ["src/main.c"]
[[targets]]
name = "tool"
language = "c"
compiler = "cc65"
sources = ["tool/t.c"]
[profiles.debug]
defines = { DEBUG = 1 }
`)
	main := write(t, root, "src/main.c", "int main(void){return 0;}\n")
	tool := write(t, root, "tool/t.c", "int x;\n")
	if err := os.MkdirAll(filepath.Join(root, "inc"), 0o755); err != nil {
		t.Fatal(err)
	}
	ws := Discover(root)
	if ws.Err != nil || ws.Project == nil {
		t.Fatalf("workspace %+v", ws)
	}
	progs := toolchain.Programs{Oscar64: "/opt/oscar64/bin/oscar64", CC65: "/opt/cc65/bin/cc65", CC65Home: "/opt/cc65/share/cc65"}
	f := ClangdToolchain(settings.Default(), progs, ws)

	tc, ok := f(main)
	if !ok || tc.Kind != lsp.Oscar64 || tc.Program != progs.Oscar64 || tc.Defines["DEBUG"] != 1 ||
		len(tc.IncludeDirs) != 1 || tc.IncludeDirs[0] != filepath.Join(root, "inc") {
		t.Fatalf("main.c: %+v", tc)
	}
	tc, _ = f(tool)
	if tc.Kind != lsp.CC65 || tc.CC65Home != progs.CC65Home || len(tc.IncludeDirs) != 0 {
		t.Fatalf("t.c: %+v", tc)
	}
	// A file outside the project uses the user's default compiler.
	s := settings.Default()
	s.Tools.DefaultCompiler = "cc65"
	tc, _ = ClangdToolchain(s, progs, ws)(filepath.Join(t.TempDir(), "x.c"))
	if tc.Kind != lsp.CC65 || len(tc.IncludeDirs) != 0 || len(tc.Defines) != 0 {
		t.Fatalf("outside: %+v", tc)
	}
	// No compiler at all: still a toolchain, with generic flags.
	tc, ok = ClangdToolchain(settings.Default(), toolchain.Programs{}, Workspace{})("/x/y.c")
	if !ok || tc.Kind != "" || !slices.Contains(tc.Flags(), "-ffreestanding") {
		t.Fatalf("bare: %+v %v", tc, ok)
	}
}

func TestNewClangdRefusals(t *testing.T) {
	s := settings.Default()
	s.LSP.Disabled = true
	if _, err := NewClangd(s, Workspace{}, nil); !errors.Is(err, ErrLSPDisabled) {
		t.Fatalf("got %v", err)
	}
	s = settings.Default()
	s.Tools.Clangd = filepath.Join(t.TempDir(), "no-such-clangd")
	if _, err := NewClangd(s, Workspace{}, nil); !errors.Is(err, settings.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	// A relative path is refused: a project must not be able to steer it.
	s.Tools.Clangd = "bin/clangd"
	if _, err := NewClangd(s, Workspace{}, nil); !errors.Is(err, settings.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestWriteProjectFlagsOnlyOnRequest(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", "[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"m.c\"]\n")
	m := write(t, root, "m.c", "int x;\n")
	ws := Discover(root)
	s := settings.Default()
	if wrote, err := WriteProjectFlags(s, ws, m); wrote || err != nil {
		t.Fatalf("wrote %v, %v without being asked", wrote, err)
	}
	if _, err := os.Stat(filepath.Join(root, "compile_flags.txt")); err == nil {
		t.Fatal("file exists")
	}
	s.LSP.FlagsInProject = true
	if wrote, err := WriteProjectFlags(s, ws, m); !wrote || err != nil {
		t.Fatalf("wrote %v, %v", wrote, err)
	}
	if _, err := os.Stat(filepath.Join(root, "compile_flags.txt")); err != nil {
		t.Fatal(err)
	}
}
