package toolchain

import (
	"path/filepath"
	"strings"
	"testing"
)

// The golden outputs follow what TRSE's CLI prints (source/misc/cli.cpp turns
// the HTML of the build log into plain text; <br> becomes a line break and
// &nbsp; a no-break space).
const trseErrOut = "Compiling 'src/main.ras' for system: C64\n" +
	"Error during parsing in file : include/util.ras\n\n" +
	"Fatal error  on line: 12 \n" +
	"Could not find variable 'foo'\n"

const trseErrMain = "Compiling 'main.ras' for system: C64\n" +
	"Error during parsing\n" +
	"Fatal error  on line: 5 \n" +
	"Syntax error: ';' expected\n\n" +
	"Warning at line 3: unused variable\n" +
	"Warning at line 4 in file 'include/util.ras': Overlapping memory regions\n"

func TestTrseParse(t *testing.T) {
	root := t.TempDir()
	m := NewMapper(root, root, true)
	ds := TrseParse(trseErrOut, m, "src/main.ras")
	if len(ds) != 1 || ds[0].File != "include/util.ras" || ds[0].Line != 12 || ds[0].Severity != Error ||
		!strings.Contains(ds[0].Message, "Could not find variable") || ds[0].Tool != "trse" {
		t.Fatalf("got %+v", ds)
	}
	ds = TrseParse(trseErrMain, m, "main.ras")
	if len(ds) != 3 {
		t.Fatalf("got %+v", ds)
	}
	if ds[0].File != "main.ras" || ds[0].Line != 5 || ds[0].Severity != Error {
		t.Errorf("error: %+v", ds[0])
	}
	if ds[1].Severity != Warning || ds[1].Line != 3 || ds[1].File != "main.ras" || ds[1].Message != "unused variable" {
		t.Errorf("warning 1: %#v", ds[1])
	}
	if ds[2].File != "include/util.ras" || ds[2].Line != 4 || ds[2].Message != "Overlapping memory regions" {
		t.Errorf("warning 2: %+v", ds[2])
	}
	if ds := TrseParse("Compiling 'a.ras' for system: C64\n", m, "a.ras"); len(ds) != 0 {
		t.Errorf("clean output gave %+v", ds)
	}
	// a path outside the project keeps the text but gets no file
	ds = TrseParse("Error during parsing in file : ../../etc/x.ras\nFatal error  on line: 1\nbad\n", m, "a.ras")
	if len(ds) != 1 || ds[0].File != "" {
		t.Errorf("outside: %+v", ds)
	}
}

func TestPlanTrse(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src", "main.ras")
	out := filepath.Join(root, "build", "game.prg")
	prj := filepath.Join(root, "build", "game.trse")
	plan, files, err := PlanTrse(TrseRequest{Root: root, Source: src, Output: out, ProjectFile: prj}, TrseTools{Trse: "/opt/trse/trse"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 {
		t.Fatalf("%d steps", len(plan.Steps))
	}
	c := plan.Steps[0]
	want := "-cli op=project project=build/game.trse input_file=src/main.ras"
	if strings.Join(c.Args, " ") != want || c.Dir != root || c.Path != "/opt/trse/trse" || c.Tool != "trse" {
		t.Fatalf("command %+v", c)
	}
	if files.Prg != filepath.Join(root, "src", "main.prg") || files.Sym != filepath.Join(root, "src", "main.sym") {
		t.Fatalf("files %+v", files)
	}
	if plan.Artifacts.PRG != out || plan.Artifacts.Labels != files.Sym {
		t.Fatalf("artifacts %+v", plan.Artifacts)
	}
	bad := []TrseRequest{
		{Root: root, Source: filepath.Join(root, "a b.ras"), Output: out, ProjectFile: prj},
		{Root: root, Source: filepath.Join(filepath.Dir(root), "x.ras"), Output: out, ProjectFile: prj},
		{Root: root, Source: src, Output: "rel.prg", ProjectFile: prj},
	}
	for _, r := range bad {
		if _, _, err := PlanTrse(r, TrseTools{Trse: "/x/trse"}); err == nil {
			t.Errorf("accepted %+v", r)
		}
	}
	if _, _, err := PlanTrse(TrseRequest{Root: root, Source: src, Output: out, ProjectFile: prj}, TrseTools{}); err == nil {
		t.Error("accepted a missing trse")
	}
}
