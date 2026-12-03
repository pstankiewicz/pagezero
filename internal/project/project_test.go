package project

import (
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestGoldenErrors(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "errors", "*.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no test data: %v", err)
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".toml")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			_, err = parse(data, t.TempDir(), false)
			if err == nil {
				t.Fatal("expected an error")
			}
			got := err.Error() + "\n"
			golden := strings.TrimSuffix(f, ".toml") + ".golden"
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			// Golden files are written with LF; normalise in case of CRLF checkout.
			if w := strings.ReplaceAll(string(want), "\r\n", "\n"); w != got {
				t.Errorf("mismatch\n--- got ---\n%s--- want ---\n%s", got, w)
			}
		})
	}
}

func TestParseOK(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "ok.toml"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	p, err := parse(data, root, false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "demo" || p.Machine != "c64" || p.DefaultProfile != "release" || len(p.Targets) != 2 {
		t.Fatalf("got %+v", p)
	}
	m := p.Targets[0]
	if m.Output != "build/main.prg" || m.Assembler != "ca65" || len(m.Sources) != 2 || m.Segments[0].Start != 0x810 {
		t.Fatalf("target 0: %+v", m)
	}
	if p.Targets[1].Language != LangAuto || p.Targets[1].Assembler != "auto" {
		t.Fatalf("target 1 defaults: %+v", p.Targets[1])
	}
	if p.Profiles["release"].Defines["FAST"] != 1 || len(p.Profiles["debug"].Defines) != 1 {
		t.Fatalf("profiles: %+v", p.Profiles)
	}
}

func TestDefaults(t *testing.T) {
	root := filepath.Join(t.TempDir(), "My Game")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := parse([]byte("[[targets]]\nsources = [\"a.asm\"]\n"), root, false)
	if err != nil {
		t.Fatal(err)
	}
	tg := p.Targets[0]
	if p.Name != "My Game" || p.DefaultProfile != "debug" || tg.Name != "main" || tg.Output != "build/main.prg" {
		t.Fatalf("got %+v %+v", p, tg)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err == nil {
		t.Fatal("expected an error for a missing file")
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("[[targets]]\nsources = [\"a.asm\"]\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Target("main"); !ok {
		t.Fatal("target not found")
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("# "+strings.Repeat("x", MaxFileSize)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("accepted a huge project file")
	}
}

func TestCheckRelPath(t *testing.T) {
	good := []string{"a.asm", "src/main.asm", "build/out.prg", "a b/c.asm", "Ünïcode/x.s", ".hidden/x"}
	for _, p := range good {
		if err := CheckRelPath(p); err != nil {
			t.Errorf("%q rejected: %v", p, err)
		}
	}
	bad := []string{
		"", "/abs", "../x", "a/../x", "a/..", "..", ".", "./a", "a/./b", "a//b", "a/", `a\b`, `\a`,
		"C:/x", "C:x", `\\srv\share`, "//srv/share/x", "a:b", "nul", "NUL.txt", "a/COM1.asm",
		"x\x00y", "x\ny", "a*b", "a?b", "a|b", "trail.", "trail ", strings.Repeat("a", 600),
		"bad\xffutf8",
	}
	for _, p := range bad {
		if err := CheckRelPath(p); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
}

func TestCaseInsensitiveDuplicates(t *testing.T) {
	src := "[[targets]]\nname = \"a\"\nsources = [\"S.asm\", \"s.ASM\"]\n[[targets]]\nname = \"A\"\nsources = [\"x.asm\"]\n"
	if _, err := parse([]byte(src), t.TempDir(), false); err != nil {
		t.Fatalf("case-sensitive: %v", err)
	}
	_, err := parse([]byte(src), t.TempDir(), true)
	if err == nil || !strings.Contains(err.Error(), "duplicate source") || !strings.Contains(err.Error(), "duplicate target name") {
		t.Fatalf("case-insensitive: %v", err)
	}
}

func TestSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "missing"), filepath.Join(root, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "inner"), filepath.Join(root, "ok")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"link/a.asm", "link", "dangling", "dangling/x.prg"} {
		if _, err := resolveIn(root, rel, false); err == nil {
			t.Errorf("%q: symlink escape accepted", rel)
		}
	}
	for _, rel := range []string{"ok/a.asm", "inner/new/dir/x.prg", "plain.asm"} {
		if _, err := resolveIn(root, rel, false); err != nil {
			t.Errorf("%q rejected: %v", rel, err)
		}
	}
	src := "[[targets]]\noutput = \"link/out.prg\"\nsources = [\"a.asm\"]\n"
	_, err := parse([]byte(src), root, false)
	if err == nil || !strings.Contains(err.Error(), "outside the project folder") {
		t.Fatalf("got %v", err)
	}
	// An output that is itself a symbolic link to a file elsewhere.
	target := filepath.Join(outside, "victim.prg")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "out.prg")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveIn(root, "out.prg", false); err == nil {
		t.Fatal("output symlink to a file outside accepted")
	}
}

func TestWithinFold(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "Proj")
	child := filepath.Join(base, "proj", "src")
	if !within(root, child, true) {
		t.Fatal("fold handling wrong")
	}
	// filepath.Rel already compares case-insensitively on Windows, so only
	// the case-sensitive systems can tell fold=false apart.
	if runtime.GOOS != "windows" && within(root, child, false) {
		t.Fatal("case ignored without fold")
	}
	if within(root, root+"2", false) || within(filepath.Join(root, "a"), root, false) {
		t.Fatal("prefix confusion")
	}
}

func TestRel(t *testing.T) {
	root := t.TempDir()
	p := &Project{Root: root}
	rel, ok := p.Rel(filepath.Join(root, "src", "a.asm"))
	if !ok || rel != "src/a.asm" {
		t.Fatalf("got %q %v", rel, ok)
	}
	for _, out := range []string{root, filepath.Dir(root), filepath.Join(root, "..", "x")} {
		if _, ok := p.Rel(out); ok {
			t.Errorf("%q reported inside", out)
		}
	}
	if _, ok := p.Rel("rel/path"); ok {
		t.Error("relative path reported inside")
	}
}
