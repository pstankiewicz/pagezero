package project

import (
	"strings"
	"testing"
)

const loaderBase = `
[[targets]]
name = "intro"
sources = ["intro.asm"]

[[targets]]
name = "part2"
sources = ["part2.asm"]

[[targets]]
name = "demo"
language = "disk"
`

func TestParseLoaderDisk(t *testing.T) {
	src := loaderBase + `loader = "spindle"
tracks = 40
entry = 0x0810
resident_page = 0x0c
buffer_page = 0x0d
zero_page = 0x02
squeeze = true
parts = [
  { target = "intro" },
  { file = "data/music.sid", load = 0x1000, offset = 0x7e, with_previous = true },
  { target = "part2" },
]
`
	p, err := parse([]byte(src), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	d := p.Targets[2]
	if d.Output != "build/demo.d64" || d.Tracks != 40 || d.DiskID != "01" || d.DiskName != "demo" || len(d.Parts) != 3 {
		t.Fatalf("%+v", d)
	}
	if d.Parts[1].Load != 0x1000 || !d.Parts[1].WithPrevious {
		t.Errorf("part: %+v", d.Parts[1])
	}
}

func TestLoaderDiskRefused(t *testing.T) {
	for name, tc := range map[string]struct{ extra, want string }{
		"unknown loader":   {`loader = "krill"` + "\nparts = [{ target = \"intro\" }]", "unknown loader"},
		"no parts":         {`loader = "spindle"`, "at least one part"},
		"both":             {`loader = "spindle"` + "\nparts = [{ target = \"intro\", file = \"a.bin\" }]", "exactly one"},
		"neither":          {`loader = "spindle"` + "\nparts = [{ load = 4096 }]", "exactly one"},
		"first with":       {`loader = "spindle"` + "\nparts = [{ target = \"intro\", with_previous = true }]", "first part"},
		"files too":        {`loader = "spindle"` + "\nparts = [{ target = \"intro\" }]\nfiles = [{ path = \"a.bin\" }]", "parts, not in programs"},
		"escape":           {`loader = "spindle"` + "\nparts = [{ file = \"../x.bin\", load = 4096 }]", ""},
		"abs":              {`loader = "spindle"` + "\nparts = [{ file = \"/etc/passwd\", load = 4096 }]", ""},
		"quote":            {`loader = "spindle"` + "\nparts = [{ file = 'a\"b.bin', load = 4096 }]", ""},
		"missing target":   {`loader = "spindle"` + "\nparts = [{ target = \"nope\" }]", "no target"},
		"self":             {`loader = "spindle"` + "\nparts = [{ target = \"demo\" }]", "hold itself"},
		"target load":      {`loader = "spindle"` + "\nparts = [{ target = \"intro\", load = 4096 }]", "load, offset"},
		"load range":       {`loader = "spindle"` + "\nparts = [{ file = \"a.bin\", load = 70000 }]", "outside"},
		"same pages":       {`loader = "spindle"` + "\nresident_page = 5\nbuffer_page = 5\nparts = [{ target = \"intro\" }]", "differ"},
		"io page":          {`loader = "spindle"` + "\nbuffer_page = 0xd2\nparts = [{ target = \"intro\" }]", "not a page"},
		"boot page":        {`loader = "spindle"` + "\nresident_page = 8\nparts = [{ target = \"intro\" }]", "boot program"},
		"zp":               {`loader = "spindle"` + "\nzero_page = 0xfc\nparts = [{ target = \"intro\" }]", "251"},
		"tracks":           {`loader = "spindle"` + "\ntracks = 36\nparts = [{ target = \"intro\" }]", "35 or 40"},
		"ext":              {`loader = "spindle"` + "\noutput = \"build/x.d81\"\nparts = [{ target = \"intro\" }]", ".d64"},
		"fields no loader": {"parts = [{ target = \"intro\" }]", "need loader"},
		"id":               {`loader = "spindle"` + "\ndisk_id = \"x\"\nparts = [{ target = \"intro\" }]", ""},
	} {
		_, err := parse([]byte(loaderBase+tc.extra+"\n"), t.TempDir(), false)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
}

func TestLoaderTargetMustWritePRG(t *testing.T) {
	src := loaderBase + "loader = \"spindle\"\nparts = [{ target = \"other\" }]\n\n[[targets]]\nname = \"other\"\nlanguage = \"disk\"\nfiles = [{ path = \"a.bin\" }]\n"
	if _, err := parse([]byte(src), t.TempDir(), false); err == nil || !strings.Contains(err.Error(), ".prg") {
		t.Fatalf("%v", err)
	}
}
