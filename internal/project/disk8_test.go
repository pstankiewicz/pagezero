package project

import (
	"strings"
	"testing"
)

func TestDisk8Keys(t *testing.T) {
	const head = `
[[targets]]
name = "main"
sources = ["main.asm"]
[[targets]]
name = "save"
output = "build/save.d64"
programs = [{ target = "main" }]
`
	good := []string{
		`disk8 = "save"`,
		`disk8 = "build/save.d64"`,
		`disk8 = 'build\save.d64'`,
		`disk8 = "Build/Save.D81"`,
		`drive8 = "none"`,
	}
	for _, g := range good {
		src := head + "[[targets]]\nname = \"game\"\nsources = [\"g.asm\"]\n" + g + "\n"
		p, err := parse([]byte(src), t.TempDir(), false)
		if err != nil {
			t.Errorf("%s: %v", g, err)
			continue
		}
		if tg, _ := p.Target("game"); tg.Disk8 == "" && tg.Drive8 == "" {
			t.Errorf("%s: keys lost", g)
		}
	}
	bad := []struct{ body, key string }{
		{`drive8 = "off"`, KeyDrive8Value},
		{"disk8 = \"save\"\ndrive8 = \"none\"", KeyDisk8Conflict},
		{`disk8 = "main"`, KeyDisk8NotDisk},
		{`disk8 = "game"`, KeyDisk8NotDisk},
		{`disk8 = "../x.d64"`, KeyDisk8Bad},
		{`disk8 = "/x/y.d64"`, KeyDisk8Bad},
		{`disk8 = "C:/x.d64"`, KeyDisk8Bad},
		{`disk8 = 'C:\x.d64'`, KeyDisk8Bad},
		{`disk8 = "build/x.prg"`, KeyDisk8Bad},
		{`disk8 = "nosuchtarget"`, KeyDisk8Bad},
		{`disk8 = "` + strings.Repeat("a", 600) + `.d64"`, KeyDisk8Bad},
	}
	for _, c := range bad {
		src := head + "[[targets]]\nname = \"game\"\nsources = [\"g.asm\"]\n" + c.body + "\n"
		_, err := parse([]byte(src), t.TempDir(), false)
		ve, ok := err.(*ValidationError)
		if !ok {
			t.Errorf("%s: %v", c.body, err)
			continue
		}
		found := false
		for _, is := range ve.Issues {
			found = found || is.Key == c.key
		}
		if !found {
			t.Errorf("%s: want key %s in %v", c.body, c.key, ve.Issues)
		}
	}
	// a disk target has no disk8 or drive8
	src := head + "[[targets]]\nname = \"d2\"\noutput = \"build/d2.d64\"\nprograms = [{ target = \"main\" }]\ndisk8 = \"save\"\n"
	if _, err := parse([]byte(src), t.TempDir(), false); err == nil {
		t.Error("a disk target with disk8 is accepted")
	}
}
