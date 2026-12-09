package build

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/disk"
)

const tapeProject = `
[[targets]]
name = "multi"
sources = ["multi.bas"]

[[targets]]
name = "tape"
output = "build/game.t64"
disk_name = "my tape"
programs = [{ target = "multi", name = "multi" }]
files = [{ path = "data/code.prg", name = "code" }]

[[targets]]
name = "raw"
output = "build/game.tap"
tape_ntsc = true
programs = [{ target = "multi", name = "multi" }]
files = [{ path = "data/code.prg", name = "code" }]
`

func tapeFiles() map[string]string {
	return map[string]string{
		"multi.bas":     "10 print 1\n",
		"data/code.prg": "\x00\xc0abcdef",
	}
}

func TestBuildTape(t *testing.T) {
	p := newProject(t, tapeProject, tapeFiles())
	for _, name := range []string{"tape", "raw"} {
		res, err := Build(context.Background(), p, name, diskOpts())
		if err != nil {
			t.Fatal(err)
		}
		if !res.OK || res.Tool != "tape" || res.Files != 2 {
			t.Fatalf("%s: %+v", name, res)
		}
		data, err := os.ReadFile(res.Output)
		if err != nil {
			t.Fatal(err)
		}
		v, err := disk.Load(res.Output, data)
		if err != nil {
			t.Fatal(err)
		}
		wantKind := map[string]string{"tape": "t64", "raw": "tap"}[name]
		if v.Kind() != wantKind {
			t.Errorf("kind %s", v.Kind())
		}
		want := [][]byte{{0x01, 0x08, 0xAA, 0xBB, 0xCC}, []byte("\x00\xc0abcdef")}
		for i, w := range want {
			got, err := v.Export(i)
			if err != nil || !bytes.Equal(got, w) {
				t.Errorf("%s file %d: %v % x", name, i, err, got)
			}
		}
		if name == "raw" && data[14] != 1 {
			t.Error("tape_ntsc: video byte is not NTSC")
		}
		if name == "tape" && string(disk.ASCII(v.Title())) != "my tape" {
			t.Errorf("tape name %q", disk.ASCII(v.Title()))
		}
	}
}

func TestBuildTapeProgramFailureLeavesNoOutput(t *testing.T) {
	p := newProject(t, tapeProject, tapeFiles())
	res, err := Build(context.Background(), p, "tape", Options{})
	if err == nil && res != nil && res.OK {
		t.Fatalf("built without a compiler: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "game.t64")); err == nil {
		t.Error("an output was written")
	}
}

func TestBuildTapeBadFile(t *testing.T) {
	files := tapeFiles()
	files["data/code.prg"] = "x" // no load address
	p := newProject(t, tapeProject, files)
	res, err := Build(context.Background(), p, "tape", diskOpts())
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Diagnostics) == 0 {
		t.Fatalf("%+v", res)
	}
}
