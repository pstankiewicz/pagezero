package project

import "testing"

func TestParseDiskTarget(t *testing.T) {
	const src = `
[[targets]]
name = "main"
sources = ["main.bas"]

[[targets]]
name = "game"
output = "build/game.d64"
disk_name = "my game"
tracks = 40
programs = [{ target = "main", name = "play" }, { target = "main2" }]
files = [{ path = "data/level 1.bin", name = "l1" }, { path = "data/intro.prg" }, { path = "data/x.dat", type = "USR" }]

[[targets]]
name = "main2"
sources = ["m2.bas"]

[[targets]]
name = "a_very_long_target_name"
language = "disk"
files = [{ path = "a.bin" }]
`
	p, err := parse([]byte(src), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	g := p.Targets[1]
	if g.Language != LangDisk || g.DiskName != "my game" || g.DiskID != "01" || g.Tracks != 40 {
		t.Fatalf("game: %+v", g)
	}
	if g.Programs[0].Name != "play" || g.Programs[1].Name != "main2" {
		t.Fatalf("programs: %+v", g.Programs)
	}
	if f := g.Files; f[0].Name != "l1" || f[0].Type != "seq" || f[1].Name != "intro" || f[1].Type != "prg" || f[2].Type != "USR" {
		t.Fatalf("files: %+v", f)
	}
	long := p.Targets[3]
	if long.Output != "build/a_very_long_target_name.d64" || long.DiskName != "a_very_long_targ" || long.Tracks != 35 || len(long.Sources) != 0 {
		t.Fatalf("long: %+v", long)
	}
	if p.Targets[0].Language != LangAuto {
		t.Fatalf("main: %+v", p.Targets[0])
	}
}
