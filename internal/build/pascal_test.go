package build

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/project"
)

func pascalProject(t *testing.T, dialect string) *project.Project {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "main.pas"), []byte("program p;\nbegin\n  writeln('hi')\nend.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	toml := "name=\"a\"\n[[targets]]\nname=\"main\"\nlanguage=\"pascal\"\nsources=[\"src/main.pas\"]\n"
	if dialect != "" {
		toml += "dialect=\"" + dialect + "\"\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildPascalOxford(t *testing.T) {
	p := pascalProject(t, "")
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Guest == nil || res.Guest.Image != "oxford_pascal" || res.Guest.Keys != "10 PROGRAM P;\nBEGIN\nWRITELN('HI')\nEND.\n\nr\n" {
		t.Fatalf("%+v %+v", res, res.Guest)
	}
}

func TestBuildPascal64HasNoRun(t *testing.T) {
	p := pascalProject(t, "pascal64")
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Guest != nil {
		t.Fatalf("%+v", res)
	}
	found := false
	for _, d := range res.Diagnostics {
		found = found || d.Key == "bld_pas_no_run"
	}
	if !found {
		t.Errorf("%+v", res.Diagnostics)
	}
}
