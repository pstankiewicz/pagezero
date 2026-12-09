package build

import (
	"context"
	"os"
	"strings"
	"testing"

	"pagezero/internal/disk"
	"pagezero/internal/lang/forth"
)

const forthProject = `
name = "f"
[[targets]]
name = "main"
language = "forth"
sources = ["src/Main.fs", "src/lib.fth"]
start = "go"
`

func TestBuildForthDisk(t *testing.T) {
	p := newProject(t, forthProject, map[string]string{
		"src/Main.fs": "\\ hi\r\n: go 1 $d020 c! ;\r\n",
		"src/lib.fth": ": sq dup * ;\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if res.Guest == nil || res.Guest.Keys != "include pzstart\n" || res.Guest.Image != "durexforth" {
		t.Fatalf("guest %+v", res.Guest)
	}
	img, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	d, err := disk.Read(img)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*disk.Entry{}
	for i := range d.Entries {
		got[disk.ASCII(d.Entries[i].Name)] = &d.Entries[i]
	}
	for _, n := range []string{"main", "lib", "pzstart"} {
		e := got[n]
		if e == nil || e.Type != disk.PRG {
			t.Fatalf("file %q: %+v (have %v)", n, e, got)
		}
	}
	if e := got["main"]; e.Name[0] != 0x4D {
		t.Errorf("name bytes % x", e.Name)
	}
	if txt := string(forth.Decode(got["pzstart"].Data)); txt != "include main\ngo\n" {
		t.Errorf("wrapper %q", txt)
	}
	if txt := string(forth.Decode(got["main"].Data)); txt != "\\ hi\n: go 1 $d020 c! ;\n" {
		t.Errorf("main %q", txt)
	}
}

func TestBuildForthNoStartTypesInclude(t *testing.T) {
	p := newProject(t, strings.Replace(forthProject, `start = "go"`, "", 1), map[string]string{
		"src/Main.fs": ": go ;\n", "src/lib.fth": "\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK || res.Guest.Keys != "include main\n" {
		t.Fatalf("err=%v res=%+v", err, res)
	}
}

func TestBuildForthProblems(t *testing.T) {
	p := newProject(t, forthProject, map[string]string{
		"src/Main.fs": ": go if ;\n", "src/lib.fth": "\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK {
		t.Fatalf("err=%v", err)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == "fth_unclosed" && d.File == "src/Main.fs" && d.Line == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("no unclosed finding: %+v", res.Diagnostics)
	}
}
