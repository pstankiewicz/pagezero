package ide

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/project"
)

func write(t *testing.T, root, rel, body string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDiscoverFolderWithProject(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", "name = \"demo\"\n[[targets]]\nsources = [\"src/game.bas\"]\n")
	game := write(t, root, "src/game.bas", "10 end\n")
	ws := Discover(root)
	if ws.Err != nil || ws.Project == nil || ws.Implicit || ws.Project.Name != "demo" {
		t.Fatalf("workspace %+v", ws)
	}
	if ws.File != game {
		t.Fatalf("file %q, want the first source %q", ws.File, game)
	}
}

func TestDiscoverFileInsideProject(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", "[[targets]]\nsources = [\"src/game.bas\"]\n")
	write(t, root, "src/game.bas", "10 end\n")
	other := write(t, root, "src/deeper/lib.bas", "10 end\n")
	ws := Discover(other)
	if ws.Err != nil || ws.Project == nil || ws.Implicit || ws.File != other || ws.Root != root {
		t.Fatalf("workspace %+v", ws)
	}
	if got := PickTarget(ws.Project, other); got != "main" {
		t.Fatalf("target %q", got)
	}
}

func TestDiscoverBrokenProject(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", "[[targets]]\nsources = [\"a.bas\"]\nexe = \"/bin/sh\"\n")
	f := write(t, root, "a.bas", "10 end\n")
	ws := Discover(f)
	if ws.Err == nil || ws.Project != nil || ws.File != f {
		t.Fatalf("workspace %+v", ws)
	}
}

func TestDiscoverImplicitProject(t *testing.T) {
	for _, name := range []string{"game.bas", "Big Game.sbas", "intro.ASM", "9 lives.bas", "demo.c", "Main.C"} {
		dir := t.TempDir()
		f := write(t, dir, name, "10 end\n")
		ws := Discover(f)
		if ws.Project == nil || !ws.Implicit || ws.File != f || ws.Root != dir {
			t.Fatalf("%s: workspace %+v", name, ws)
		}
		tg := ws.Project.Targets[0]
		if len(tg.Sources) != 1 || tg.Sources[0] != name {
			t.Fatalf("%s: sources %v", name, tg.Sources)
		}
		out, err := ws.Project.Resolve(tg.Output)
		if err != nil || filepath.Dir(out) != filepath.Join(dir, "build") {
			t.Fatalf("%s: output %q (%v)", name, tg.Output, err)
		}
		if got := PickTarget(ws.Project, f); got != tg.Name {
			t.Fatalf("%s: target %q", name, got)
		}
	}
}

func TestDiscoverPlainFile(t *testing.T) {
	dir := t.TempDir()
	f := write(t, dir, "notes.txt", "hello\n")
	ws := Discover(f)
	if ws.Project != nil || ws.File != f || ws.Err != nil {
		t.Fatalf("workspace %+v", ws)
	}
	if ws := Discover(filepath.Join(dir, "missing.bas")); ws.Project != nil || ws.File == "" {
		t.Fatalf("workspace %+v", ws)
	}
	if ws := Discover(dir); ws.Project != nil || ws.File != "" {
		t.Fatalf("a folder without pagezero.toml must open nothing: %+v", ws)
	}
}

func TestPickTargetByFile(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", "[[targets]]\nname = \"one\"\nsources = [\"a.bas\"]\n[[targets]]\nname = \"two\"\nsources = [\"b.bas\"]\n")
	a := write(t, root, "a.bas", "10 end\n")
	b := write(t, root, "b.bas", "10 end\n")
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if PickTarget(p, a) != "one" || PickTarget(p, b) != "two" || PickTarget(p, filepath.Join(root, "x.bas")) != "one" {
		t.Fatal("wrong targets")
	}
}

type keyCase struct {
	name key.Name
	mods key.Modifiers
	want Command
}

// runKey is Build and Run: Ctrl+F5, and Cmd+R on a Mac, where macOS takes
// Ctrl+F5.
func runKey() keyCase {
	if runtime.GOOS == "darwin" {
		return keyCase{"R", key.ModCommand, CmdRun}
	}
	return keyCase{key.NameF5, key.ModCtrl, CmdRun}
}

func runToCursorMod() key.Modifiers {
	if runtime.GOOS == "darwin" {
		return key.ModCommand
	}
	return key.ModCtrl
}

func TestMatchBindings(t *testing.T) {
	cases := []keyCase{
		{"B", key.ModShortcut | key.ModShift, CmdBuild},
		{"M", key.ModShortcut | key.ModShift, CmdToggleProblems},
		runKey(),
		{key.NameF5, key.ModShift, CmdStop},
		{key.NameF8, 0, CmdNextProblem},
		{key.NameF8, key.ModShift, CmdPrevProblem},
		{key.NameF5, 0, CmdDebug},
		{key.NameF6, 0, CmdPause},
		{key.NameF9, 0, CmdToggleBreakpoint},
		{key.NameF10, 0, CmdStepOver},
		{key.NameF10, runToCursorMod(), CmdRunToCursor},
		{key.NameF11, 0, CmdStepInto},
		{key.NameF11, key.ModShift, CmdStepOut},
	}
	for _, c := range cases {
		got, ok := Match(key.Event{Name: c.name, Modifiers: c.mods, State: key.Press})
		if !ok || got != c.want {
			t.Errorf("%s+%v = %q, %v; want %q", c.name, c.mods, got, ok, c.want)
		}
		if _, ok := Match(key.Event{Name: c.name, Modifiers: c.mods, State: key.Release}); ok {
			t.Errorf("%s matched on release", c.name)
		}
	}
	k := DefaultKeymap()
	global := 0
	for _, b := range k.Bindings() {
		if !b.Local {
			global++
		}
	}
	if len(k.Filters()) != global {
		t.Error("one filter per global binding")
	}
}

func TestDispatcher(t *testing.T) {
	var d Dispatcher
	n := 0
	d.On(CmdBuild, func() { n++ })
	if !d.Do("build") || n != 1 {
		t.Fatal("handler not run by id")
	}
	if d.Do(CmdRun) {
		t.Fatal("Do reported a handler for an unregistered command")
	}
}
