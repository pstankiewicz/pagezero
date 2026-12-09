package build

// A shell script stands in for TRSE (so the tests need no TRSE): like the
// real one it reads "name=value" words, runs in the project folder, writes
// <source>.prg and <source>.sym next to the source on success, and on failure
// prints the text TRSE prints and exits with status 1.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

const trseToml = "[[targets]]\nlanguage = \"trse\"\nsources = [\"src/main.ras\"]\n"

var trseFiles = map[string]string{
	"src/main.ras": "program Main;\nbegin\nend.\n",
}

func fakeTrse(t *testing.T, fail bool) toolchain.TrseTools {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for TRSE is a shell script")
	}
	dir := t.TempDir()
	body := "#!/bin/sh\n" +
		"[ \"$1\" = -cli ] || exit 2\n" +
		"for a in \"$@\"; do case \"$a\" in input_file=*) in=\"${a#input_file=}\";; project=*) prj=\"${a#project=}\";; esac; done\n" +
		"[ -f \"$prj\" ] || { echo \"Could not find file: $prj\"; exit 1; }\n" +
		"echo \"Compiling '$in' for system: C64\"\n"
	if fail {
		body += "printf 'Error during parsing\\n\\nFatal error  on line: 2 \\nUnknown symbol\\n'\nexit 1\n"
	} else {
		body += "b=\"${in%.ras}\"\nprintf '\\001\\010\\140\\000' > \"$b.prg\"\nprintf 'al  $0810 .start\\n' > \"$b.sym\"\n"
	}
	script := filepath.Join(dir, "trse")
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return toolchain.TrseTools{Trse: script}
}

func TestBuildTrse(t *testing.T) {
	p := newProject(t, trseToml, copyFiles(trseFiles))
	tools := fakeTrse(t, false)
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), TrseTools: &tools, Trusted: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Language != project.LangTrse || res.Tool != "trse" || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v\n%s", res, res.ToolOutput)
	}
	if want := filepath.Join(p.Root, "build", "main.prg"); res.Output != want {
		t.Fatalf("output %q, want %q", res.Output, want)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "main.trse")); err != nil {
		t.Fatalf("no generated project file: %v", err)
	}
	if res.Debug == nil || len(res.Debug.Symbols()) == 0 {
		t.Fatalf("no labels read: %+v", res.Debug)
	}
}

func TestBuildTrseErrors(t *testing.T) {
	p := newProject(t, trseToml, copyFiles(trseFiles))
	tools := fakeTrse(t, true)
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), TrseTools: &tools, Trusted: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Diagnostics) != 1 {
		t.Fatalf("result: %+v", res)
	}
	d := res.Diagnostics[0]
	if d.File != "src/main.ras" || d.Line != 2 || d.Message != "Unknown symbol" || d.Tool != "trse" {
		t.Fatalf("diagnostic %+v", d)
	}
}

func TestBuildTrseNeedsTrust(t *testing.T) {
	p := newProject(t, trseToml, copyFiles(trseFiles))
	tools := fakeTrse(t, false)
	_, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), TrseTools: &tools})
	if !errors.Is(err, ErrNeedsTrust) || !errors.Is(err, ErrNeedsTrustTRSE) {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildTrseMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	p := newProject(t, trseToml, copyFiles(trseFiles))
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), Trusted: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Diagnostics) != 1 || res.Diagnostics[0].Key != KeyTrseNoProgram {
		t.Fatalf("result: %+v", res)
	}
}

func TestBuildTrseUsesProjectFile(t *testing.T) {
	files := map[string]string{"game.trse": "system = C64\n", "src/main.ras": trseFiles["src/main.ras"]}
	p := newProject(t, trseToml, copyFiles(files))
	tools := fakeTrse(t, false)
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), TrseTools: &tools, Trusted: true})
	if err != nil || !res.OK {
		t.Fatalf("err %v res %+v", err, res)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "main.trse")); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("a project file was generated although the project has one: %v", err)
	}
}
