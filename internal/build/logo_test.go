package build

import (
	"context"
	"os"
	"strings"
	"testing"

	"pagezero/internal/disk"
)

const logoProject = `
name = "l"
[[targets]]
name = "main"
language = "logo"
sources = ["src/Main.lgo"]
start = "square"
`

func TestBuildLogoDiskAndKeys(t *testing.T) {
	p := newProject(t, logoProject, map[string]string{
		"src/Main.lgo": "TO SQUARE :S\r\n  REPEAT 4 [FD :S RT 90] ; sides\r\nEND\r\nDRAW\r\n",
	})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil || !res.OK {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	g := res.Guest
	if g == nil || g.Image != "logo" || !g.ImageDisk || len(g.Boot) != 1 || g.Ready != "welcome to logo" {
		t.Fatalf("guest %+v", g)
	}
	if want := "DEFINE \"SQUARE [[:S] [REPEAT 4 [FD :S RT 90]]]\nDRAW\nSQUARE\n"; g.Keys != want {
		t.Errorf("keys %q want %q", g.Keys, want)
	}
	img, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	d, err := disk.Read(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Entries) != 1 || d.Entries[0].Type != disk.SEQ || disk.ASCII(d.Entries[0].Name) != "main.logo" {
		t.Fatalf("entries %+v", d.Entries)
	}
	if !strings.HasPrefix(string(d.Entries[0].Data), "TO SQUARE") {
		t.Errorf("data %q", d.Entries[0].Data)
	}
}

func TestBuildLogoProblems(t *testing.T) {
	long := "TO BIG\n" + strings.Repeat("FD 10 ", 50) + "\nEND\n"
	p := newProject(t, logoProject, map[string]string{"src/Main.lgo": long})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("a procedure too long to type built: %+v", res.Diagnostics)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == "bld_guest_typed" {
			found = true
		}
	}
	if !found {
		t.Errorf("diagnostics %+v", res.Diagnostics)
	}
}
