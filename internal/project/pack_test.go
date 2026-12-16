package project

import "testing"

func TestPackTarget(t *testing.T) {
	ok := "[[targets]]\nsources = [\"main.asm\"]\npack = \"exomizer\"\npack_start = 0x0810\npack_options = [\"-q\", \"-p8\"]\n"
	p, err := parse([]byte(ok), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if tg := p.Targets[0]; tg.Pack != "exomizer" || tg.PackStart != 0x0810 || len(tg.PackOptions) != 2 {
		t.Errorf("target: %+v", tg)
	}
	// Another packer is named by ID; its program is in the user's settings.
	if _, err := parse([]byte("[[targets]]\nsources = [\"main.asm\"]\npack = \"pucrunch\"\npack_start = 2061\n"), t.TempDir(), false); err != nil {
		t.Errorf("custom packer: %v", err)
	}
	for name, body := range map[string]string{
		"path as packer":       "pack = \"/usr/bin/exomizer\"",
		"upper case":           "pack = \"Exomizer\"",
		"program key":          "pack = \"exomizer\"\npack_program = \"/bin/sh\"",
		"args key":             "pack = \"exomizer\"\npack_args = [\"x\"]",
		"output option":        "pack = \"exomizer\"\npack_options = [\"-o/tmp/x\"]",
		"list option":          "pack = \"exomizer\"\npack_options = [\"@/etc/passwd\"]",
		"passes out of range":  "pack = \"exomizer\"\npack_options = [\"-p99\"]",
		"options w/o exomizer": "pack = \"mine\"\npack_options = [\"-q\"]",
		"options w/o pack":     "pack_options = [\"-q\"]",
		"start w/o pack":       "pack_start = 2061",
		"start too big":        "pack = \"exomizer\"\npack_start = 70000",
		"start negative":       "pack = \"exomizer\"\npack_start = -1",
		"too many options":     "pack = \"exomizer\"\npack_options = [\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\",\"-q\"]",
	} {
		if _, err := parse([]byte("[[targets]]\nsources = [\"main.asm\"]\n"+body+"\n"), t.TempDir(), false); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The other packers PageZero knows take their own options.
	for _, body := range []string{
		"pack = \"tscrunch\"\npack_options = [\"-q\", \"-b\", \"-x2\"]",
		"pack = \"dali\"\npack_start = 0xC000\npack_options = [\"--small\", \"--effect\", \"--cli\"]",
	} {
		if _, err := parse([]byte("[[targets]]\nsources = [\"main.asm\"]\n"+body+"\n"), t.TempDir(), false); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	for name, body := range map[string]string{
		"tscrunch address":     "pack = \"tscrunch\"\npack_options = [\"-x\"]",
		"tscrunch dali option": "pack = \"tscrunch\"\npack_options = [\"--small\"]",
		"dali file":            "pack = \"dali\"\npack_options = [\"--prefix-file\"]",
		"dali sfx":             "pack = \"dali\"\npack_options = [\"--sfx_plus4\"]",
		"exomizer dali option": "pack = \"exomizer\"\npack_options = [\"--small\"]",
		"zx0 is data only":     "pack = \"zx0\"",
	} {
		if _, err := parse([]byte("[[targets]]\nsources = [\"main.asm\"]\n"+body+"\n"), t.TempDir(), false); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A disk target cannot be packed.
	if _, err := parse([]byte("[[targets]]\nname = \"d\"\noutput = \"build/d.d64\"\npack = \"exomizer\"\n"), t.TempDir(), false); err == nil {
		t.Error("a disk target was accepted with pack")
	}
}
