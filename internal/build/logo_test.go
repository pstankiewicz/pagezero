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
	if want := "SETDISK 9\nREAD \"MAIN\n"; g.Keys != want || g.Last != "SQUARE\n" {
		t.Errorf("keys %q last %q, want %q and the start line", g.Keys, g.Last, want)
	}
	img, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	d, err := disk.Read(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Entries) != 1 || d.Entries[0].Type != disk.PRG || disk.ASCII(d.Entries[0].Name) != "main.logo" {
		t.Fatalf("entries %+v", d.Entries)
	}
	if !strings.HasPrefix(string(d.Entries[0].Data), "\x00\x20; ") && !strings.HasPrefix(string(d.Entries[0].Data), "\x00\x20TO SQUARE") {
		t.Errorf("data %q", d.Entries[0].Data)
	}
}

func TestBuildLogoLongName(t *testing.T) {
	p := newProject(t, strings.Replace(logoProject, "src/Main.lgo", "src/averylongname.lgo", 1), map[string]string{"src/averylongname.lgo": "TO A\nEND\n"})
	res, err := Build(context.Background(), p, "main", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("a name Logo cannot read built: %+v", res.Diagnostics)
	}
	for _, d := range res.Diagnostics {
		if d.Key == "bld_guest_typed" {
			return
		}
	}
	t.Errorf("diagnostics %+v", res.Diagnostics)
}
