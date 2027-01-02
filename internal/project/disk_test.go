package project

import (
	"strings"
	"testing"

	"pagezero/internal/disk"
)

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

func TestParseDiskFormats(t *testing.T) {
	const src = `
[[targets]]
name = "a"
output = "build/a.d71"
files = [{ path = "a.bin" }]

[[targets]]
name = "b"
output = "build/b.D81"
error_info = true
files = [{ path = "a.bin" }]

[[targets]]
name = "c"
output = "build/c.d71"
tracks = 35
files = [{ path = "a.bin" }]

[[targets]]
name = "d"
output = "build/d.d81"
tracks = 40
files = [{ path = "a.bin" }]
`
	_, err := parse([]byte(src), t.TempDir(), false)
	ve, ok := err.(*ValidationError)
	if !ok || len(ve.Issues) != 2 || ve.Issues[0].Key != "disk_tracks_fixed" || ve.Issues[1].Key != "disk_tracks_fixed" {
		t.Fatalf("%v", err)
	}
	p, err := parse([]byte(strings.Replace(strings.Replace(src, "tracks = 35\n", "", 1), "tracks = 40\n", "", 1)), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a, b := p.Targets[0], p.Targets[1]
	if a.Language != LangDisk || a.Tracks != 70 || a.DiskFormat() != disk.D71 || b.Tracks != 80 || b.DiskFormat() != disk.D81 || !b.ErrorInfo {
		t.Fatalf("%+v %+v", a, b)
	}
}

func TestParseDiskInterleave(t *testing.T) {
	const ok = `
[[targets]]
name = "g"
output = "build/g.d64"
interleave = 15
programs = [{ target = "m", interleave = 4 }]
files = [{ path = "a.bin", interleave = 16 }]

[[targets]]
name = "m"
sources = ["m.bas"]
`
	p, err := parse([]byte(ok), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	g := p.Targets[0]
	if g.Interleave != 15 || g.Programs[0].Interleave != 4 || g.Files[0].Interleave != 16 {
		t.Fatalf("%+v", g)
	}
	for _, c := range []struct{ from, to, field, key string }{
		{"interleave = 15", "interleave = 17", "targets[0].interleave", "prj_disk_interleave"},
		{"interleave = 4", "interleave = -1", "targets[0].programs[0].interleave", "prj_disk_interleave"},
		{"interleave = 16", "interleave = 17", "targets[0].files[0].interleave", "prj_disk_interleave"},
		{"build/g.d64", "build/g.d81\"\ntracks = 80\n#", "", ""},
	} {
		src := strings.Replace(ok, c.from, c.to, 1)
		_, err := parse([]byte(src), t.TempDir(), false)
		if c.key == "" {
			if err != nil { // 16 and 15 are fine on a .d81 too
				t.Errorf("%s: %v", c.to, err)
			}
			continue
		}
		ve, isVE := err.(*ValidationError)
		if !isVE || len(ve.Issues) != 1 || ve.Issues[0].Key != c.key || ve.Issues[0].Field != c.field {
			t.Errorf("%s: %v", c.to, err)
		}
	}
	// Not on a program target.
	_, err = parse([]byte("[[targets]]\nname = \"m\"\nsources = [\"m.bas\"]\ninterleave = 5\n"), t.TempDir(), false)
	if ve, isVE := err.(*ValidationError); !isVE || ve.Issues[0].Key != "prj_disk_fields" {
		t.Errorf("non-disk target: %v", err)
	}
}
