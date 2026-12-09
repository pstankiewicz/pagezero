package build

import (
	"context"
	"os"
	"strings"
	"testing"

	"pagezero/internal/disk"
	"pagezero/internal/lang/comal"
)

const comalProject = `
name = "c"
[[targets]]
name = "main"
language = "comal"
sources = ["src/Main.cml", "src/lib.cml"]
`

func TestBuildComalDisk(t *testing.T) {
	p := newProject(t, comalProject, map[string]string{
		"src/Main.cml": "// hi\r\nPRINT \"x\"\r\n",
		"src/lib.cml":  "100 PROC a\n200 ENDPROC a\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if res.Guest == nil || res.Guest.Keys != "enter \"MAIN\"\nrun\n" || res.Guest.Image != "comal80" {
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
	for _, n := range []string{"main", "lib"} {
		if e := got[n]; e == nil || e.Type != disk.SEQ {
			t.Fatalf("file %q: %+v", n, e)
		}
	}
	if txt := string(comal.Decode(got["main"].Data)); txt != "0010 // hi\n0020 PRINT \"x\"\n" {
		t.Errorf("main %q", txt)
	}
	if txt := string(comal.Decode(got["lib"].Data)); txt != "0100 PROC a\n0200 ENDPROC a\n" {
		t.Errorf("lib %q", txt)
	}
}

func TestBuildComalProblems(t *testing.T) {
	p := newProject(t, comalProject, map[string]string{
		"src/Main.cml": "PRINT 1\nWHILE x DO\n", "src/lib.cml": "NULL\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK {
		t.Fatalf("err=%v", err)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == "cml_unclosed" && d.File == "src/Main.cml" && d.Line == 2 {
			found = true
		}
	}
	if !found {
		t.Errorf("no unclosed finding: %+v", res.Diagnostics)
	}
}

func TestBuildComalTooLong(t *testing.T) {
	src := strings.Repeat("NULL\n", 10000)
	p := newProject(t, comalProject, map[string]string{"src/Main.cml": src, "src/lib.cml": "NULL\n"})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || res.OK {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	ok := false
	for _, d := range res.Diagnostics {
		if d.Key == "bld_cml_too_long" && d.Line > 9000 {
			ok = true
		}
	}
	if !ok {
		t.Errorf("%+v", res.Diagnostics)
	}
}
