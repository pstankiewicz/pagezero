package templates_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/templates"
	"pagezero/internal/toolchain"
)

func create(t *testing.T, id string) *project.Project {
	t.Helper()
	dir, err := templates.Create(id, "Demo "+id, t.TempDir())
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	if p.Name != "Demo "+id {
		t.Errorf("%s: project name %q", id, p.Name)
	}
	return p
}

func TestEveryTemplateInstantiatesAndLoads(t *testing.T) {
	if len(templates.All()) != 27 {
		t.Fatalf("%d templates", len(templates.All()))
	}
	for _, tpl := range templates.All() {
		p := create(t, tpl.ID)
		if len(p.Targets) == 0 {
			t.Fatalf("%s: no target", tpl.ID)
		}
		for _, tg := range p.Targets {
			for _, s := range tg.Sources {
				abs, err := p.Resolve(s)
				if err != nil {
					t.Fatalf("%s: %v", tpl.ID, err)
				}
				data, err := os.ReadFile(abs)
				if err != nil || len(data) == 0 {
					t.Errorf("%s: source %s: %v", tpl.ID, s, err)
				}
			}
		}
		// No placeholder is left, and no file names a program to run.
		fl, err := tpl.Files("x")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fl {
			if strings.Contains(string(f.Data), "@NAME@") || strings.Contains(string(f.Data), "@COMPILER@") {
				t.Errorf("%s: %s keeps a placeholder", tpl.ID, f.Path)
			}
			if strings.Contains(string(f.Data), "\r") {
				t.Errorf("%s: %s has CR", tpl.ID, f.Path)
			}
		}
	}
}

func TestTemplateSize(t *testing.T) {
	total := 0
	for _, tpl := range templates.All() {
		fl, err := tpl.Files("x")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fl {
			total += len(f.Data)
		}
	}
	if total > 40<<10 {
		t.Errorf("templates take %d bytes", total)
	}
}

func buildOf(t *testing.T, id string) (*build.Result, *project.Project) {
	t.Helper()
	p := create(t, id)
	// Only the built-in tools: no external assembler or compiler.
	res, err := build.Build(context.Background(), p, "main",
		build.Options{Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	if !res.OK {
		t.Fatalf("%s: build failed: %+v\n%s", id, res.Diagnostics, res.ToolOutput)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("%s: %v", id, d)
	}
	return res, p
}

func TestBuiltInTemplatesBuild(t *testing.T) {
	for _, tc := range []struct {
		id   string
		tool string
	}{
		{"basic-game", "basic"},
		{"sbasic-asm", "sbasic"},
		{"simons-basic", "basic"},
		{"tsb", "basic"},
		{"asm-irq", "zpasm"},
		{"intro", "zpasm"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			res, p := buildOf(t, tc.id)
			if res.Tool != tc.tool || res.LoadAddress != 0x0801 || res.Size < 20 {
				t.Fatalf("result: %+v", res)
			}
			if rel, ok := p.Rel(res.Output); !ok || rel != "build/main.prg" {
				t.Fatalf("output %q", res.Output)
			}
		})
	}
}

func TestIntroHasMusicAndLogo(t *testing.T) {
	res, _ := buildOf(t, "intro")
	prg, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	// The tune writes the SID gate register and the logo data is there.
	if !strings.Contains(string(prg), "\xd4") || len(prg) < 200 {
		t.Fatalf("intro is only %d bytes", len(prg))
	}
	if res.Debug == nil {
		t.Fatal("no debug info")
	}
	for _, l := range []string{"music_play", "logo_data", "draw_logo"} {
		if _, ok := res.Debug.Lookup(l); !ok {
			t.Errorf("symbol %s is missing", l)
		}
	}
}

func TestCAndProg8Templates(t *testing.T) {
	for _, tc := range []struct {
		id, compiler, lang string
	}{
		{"c-cc65", "cc65", "c"},
		{"c-oscar64", "oscar64", "c"},
		{"c-llvm-mos", "llvm-mos", "c"},
		{"prog8", "", "prog8"},
	} {
		p := create(t, tc.id)
		tg := p.Targets[0]
		if string(tg.Language) != tc.lang || tc.compiler != "" && tg.Compiler != tc.compiler {
			t.Errorf("%s: target %+v", tc.id, tg)
		}
		src, err := p.Resolve(tg.Sources[0])
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		s := string(data)
		if strings.Count(s, "{") != strings.Count(s, "}") || strings.Count(s, "(") != strings.Count(s, ")") {
			t.Errorf("%s: unbalanced brackets in %s", tc.id, tg.Sources[0])
		}
		if tc.lang == "c" && !strings.Contains(s, "int main(") {
			t.Errorf("%s: no main", tc.id)
		}
		if tc.lang == "prog8" && !strings.Contains(s, "sub start()") {
			t.Errorf("%s: no start", tc.id)
		}
	}
}

func TestCreateNeverOverwrites(t *testing.T) {
	parent := t.TempDir()
	// A non-empty folder is refused and left alone.
	dir := filepath.Join(parent, "Taken")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "pagezero.toml")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := templates.Create("intro", "Taken", parent); !errors.Is(err, templates.ErrExists) {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(keep); string(b) != "mine" {
		t.Fatal("an existing file was changed")
	}
	// A file with the name is refused too.
	if err := os.WriteFile(filepath.Join(parent, "File"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := templates.Create("intro", "File", parent); !errors.Is(err, templates.ErrExists) {
		t.Fatalf("err = %v", err)
	}
	// An empty folder is used.
	empty := filepath.Join(parent, "Empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := templates.Create("intro", "Empty", parent); err != nil || got != empty {
		t.Fatalf("got %q, %v", got, err)
	}
	// The second time it exists.
	if _, err := templates.Create("intro", "Empty", parent); !errors.Is(err, templates.ErrExists) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateRefusesSymlinkAndBadParent(t *testing.T) {
	parent := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(parent, "Link")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	if _, err := templates.Create("intro", "Link", parent); !errors.Is(err, templates.ErrExists) {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Fatal("wrote through a symbolic link")
	}
	if _, err := templates.Create("intro", "X", filepath.Join(parent, "nope")); !errors.Is(err, templates.ErrNoParent) {
		t.Fatalf("err = %v", err)
	}
	if _, err := templates.Create("intro", "X", ""); !errors.Is(err, templates.ErrNoParent) {
		t.Fatalf("err = %v", err)
	}
	if _, err := templates.Create("nope", "X", parent); !errors.Is(err, templates.ErrNoTemplate) {
		t.Fatalf("err = %v", err)
	}
	if _, err := templates.Create("intro", "../X", parent); err == nil {
		t.Fatal("a path was accepted as a name")
	}
}

func TestValidateName(t *testing.T) {
	good := []string{"game", "My Game", "a.b", "demo-2", "demo_2", "Zażółć", "x", strings.Repeat("a", templates.MaxNameLen)}
	for _, n := range good {
		if err := templates.ValidateName(n); err != nil {
			t.Errorf("%q: %v", n, err)
		}
	}
	bad := map[string]error{
		"": templates.ErrNameEmpty,
		strings.Repeat("a", templates.MaxNameLen+1): templates.ErrNameLong,
		"..":             templates.ErrNameEdge,
		".":              templates.ErrNameEdge,
		".hidden":        templates.ErrNameEdge,
		"-x":             templates.ErrNameEdge,
		"x.":             templates.ErrNameEdge,
		"x ":             templates.ErrNameEdge,
		" x":             templates.ErrNameEdge,
		"a/b":            templates.ErrNameChars,
		`a\b`:            templates.ErrNameChars,
		"../x":           templates.ErrNameChars,
		`..\x`:           templates.ErrNameChars,
		"C:":             templates.ErrNameChars,
		"C:x":            templates.ErrNameChars,
		`\\server\share`: templates.ErrNameChars,
		"a*b":            templates.ErrNameChars,
		`a"b`:            templates.ErrNameChars,
		"a\x00b":         templates.ErrNameChars,
		"a\nb":           templates.ErrNameChars,
		"a\xffb":         templates.ErrNameChars,
		"CON":            templates.ErrNameReserved,
		"con":            templates.ErrNameReserved,
		"Nul":            templates.ErrNameReserved,
		"aux.txt":        templates.ErrNameReserved,
		"COM1":           templates.ErrNameReserved,
		"lpt9":           templates.ErrNameReserved,
		"PRN.x.y":        templates.ErrNameReserved,
	}
	for n, want := range bad {
		if err := templates.ValidateName(n); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", n, err, want)
		}
	}
}

func TestNoProgramsInTemplates(t *testing.T) {
	// The project loader rejects program names; load every template as is.
	for _, tpl := range templates.All() {
		fl, err := tpl.Files("Check")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range fl {
			if f.Path == project.FileName {
				found = true
				for _, key := range []string{"exe", "args", "command", "program", "emulator", "vice", "tool", "script"} {
					if strings.Contains(strings.ToLower(string(f.Data)), "\n"+key+" ") {
						t.Errorf("%s: %s sets %q", tpl.ID, f.Path, key)
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: no %s", tpl.ID, project.FileName)
		}
	}
}

// TestEveryTemplateHasAGitIgnore checks that the build output is ignored and
// the sources and assets of the template are not, with the real git when it
// is installed.
func TestEveryTemplateHasAGitIgnore(t *testing.T) {
	prog, lookErr := exec.LookPath("git")
	for _, tpl := range templates.All() {
		dir, err := templates.Create(tpl.ID, "Demo", t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
		if err != nil || string(data) != templates.GitIgnore {
			t.Fatalf("%s: .gitignore: %v", tpl.ID, err)
		}
		if lookErr != nil {
			continue
		}
		run := func(args ...string) (string, error) {
			cmd := exec.Command(prog, append([]string{"-C", dir}, args...)...)
			cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
			out, err := cmd.CombinedOutput()
			return string(out), err
		}
		if out, err := run("init", "-q"); err != nil {
			t.Fatalf("%s: init: %v %s", tpl.ID, err, out)
		}
		for _, p := range []string{"build/main.prg", "build/x/y.d64", ".DS_Store", "src/.DS_Store", "Thumbs.db", "a.asm~", ".a.asm.swp", ".pagezero-x.tmp", ".a.asm.pagezero-123456", ".a.asm.pagezero-bak-123", "src/.m.asm.pagezero-a1b2c3d4e5f6"} {
			if _, err := run("check-ignore", "-q", "--", p); err != nil {
				t.Errorf("%s: %s is not ignored", tpl.ID, p)
			}
		}
		fl, _ := tpl.Files("x")
		for _, f := range fl {
			if _, err := run("check-ignore", "-q", "--", f.Path); err == nil {
				t.Errorf("%s: the asset %s is ignored", tpl.ID, f.Path)
			}
		}
		for _, p := range []string{"src/main.asm", "data/logo.koa", "music/tune.sid", "disk/game.d64", "pagezero.toml", "gfx/sprites.spd", "notes.md"} {
			if _, err := run("check-ignore", "-q", "--", p); err == nil {
				t.Errorf("%s: %s is ignored", tpl.ID, p)
			}
		}
	}
}

func TestAsmIrqHasADiskTarget(t *testing.T) {
	p := create(t, "asm-irq")
	if p.Targets[0].Name != "main" {
		t.Fatalf("the first target is %q, Build and Run use it", p.Targets[0].Name)
	}
	tg, ok := p.TargetWritingTo("build/disk.d64")
	if !ok || len(tg.Programs) != 1 {
		t.Fatalf("no disk target: %+v", p.Targets)
	}
	res, err := build.Build(context.Background(), p, "disk",
		build.Options{Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
	if err != nil || !res.OK {
		t.Fatalf("disk build: %v %+v", err, res)
	}
	if st, err := os.Stat(filepath.Join(p.Root, "build", "disk.d64")); err != nil || st.Size() < 174848 {
		t.Errorf("image: %v", err)
	}
}

// The trackmo template: the parts build with the built-in assembler at the
// addresses the loader call relies on, and the disk target names Spindle.
func TestTrackmoTemplate(t *testing.T) {
	p := create(t, "trackmo")
	tg, ok := p.Target("demo")
	if !ok || tg.Loader != "spindle" || len(tg.Parts) != 2 || tg.Output != "build/demo.d64" {
		t.Fatalf("demo target: %+v", tg)
	}
	for name, load := range map[string]uint16{"intro": 0x0800, "part2": 0x2000} {
		res, err := build.Build(context.Background(), p, name, build.Options{Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
		if err != nil || !res.OK || len(res.Diagnostics) != 0 {
			t.Fatalf("%s: %v %+v", name, err, res)
		}
		if res.LoadAddress != load {
			t.Errorf("%s loads at $%04X, want $%04X", name, res.LoadAddress, load)
		}
	}
}

// With a real spin (PAGEZERO_TEST_SPIN) the whole disk is built.
func TestTrackmoTemplateRealSpin(t *testing.T) {
	prog := os.Getenv("PAGEZERO_TEST_SPIN")
	if prog == "" {
		t.Skip("set PAGEZERO_TEST_SPIN to the path of a real spin to run this test")
	}
	p := create(t, "trackmo")
	s := settings.Default()
	s.Tools.Spindle = prog
	res, err := build.Build(context.Background(), p, "demo", build.Options{Settings: s, Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
}
