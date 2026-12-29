package mcp

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func disk8Files() map[string]string {
	return map[string]string{
		"pagezero.toml": `name = "demo"
[[targets]]
name = "main"
sources = ["src/main.asm"]
[[targets]]
name = "keyed"
sources = ["src/main.asm"]
output = "build/keyed.prg"
disk8 = "save"
[[targets]]
name = "off"
sources = ["src/main.asm"]
output = "build/off.prg"
drive8 = "none"
[[targets]]
name = "save"
output = "build/save.d64"
programs = [{ target = "main", name = "game" }]
[[targets]]
name = "other"
output = "build/other.d64"
programs = [{ target = "main", name = "game" }]
`,
		"src/main.asm":   "* = $0801\n        lda #1\n        rts\n",
		"build/disk.d64": "not a real image, only a file",
	}
}

func TestRunDisk8(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	t.Setenv("LC_ALL", "en_US.UTF-8")
	r := newRig(t, opts{files: disk8Files()})
	r.init()
	ok := func(args map[string]any) {
		t.Helper()
		got := r.ok("run", args)
		if got["started"] != true {
			t.Fatalf("run %v", got)
		}
		<-r.sessions // the rig holds four
	}
	// a disk target, built first
	ok(map[string]any{"target": "main", "debug": false, "disk8": "save"})
	if c := r.lastCfg(); !strings.HasSuffix(filepath.ToSlash(c.Disk8), "build/save.d64") || c.NoDrive8 || c.Disk8RO {
		t.Errorf("cfg %+v", c)
	}
	r.ok("stop", nil)
	// a path, with backslashes as on Windows
	ok(map[string]any{"target": "main", "debug": false, "disk8": `build\disk.d64`})
	if c := r.lastCfg(); !strings.HasSuffix(filepath.ToSlash(c.Disk8), "build/disk.d64") {
		t.Errorf("path cfg %+v", c)
	}
	r.ok("stop", nil)
	// drive off
	ok(map[string]any{"target": "main", "debug": false, "drive8": "none"})
	if c := r.lastCfg(); !c.NoDrive8 || c.Disk8 != "" {
		t.Errorf("none cfg %+v", c)
	}
	r.ok("stop", nil)
	// the target's keys apply, and a call replaces them
	ok(map[string]any{"target": "keyed", "debug": false})
	if c := r.lastCfg(); !strings.HasSuffix(filepath.ToSlash(c.Disk8), "build/save.d64") {
		t.Errorf("keyed cfg %+v", c)
	}
	r.ok("stop", nil)
	ok(map[string]any{"target": "keyed", "debug": false, "drive8": "none"})
	if c := r.lastCfg(); !c.NoDrive8 || c.Disk8 != "" {
		t.Errorf("keyed none cfg %+v", c)
	}
	r.ok("stop", nil)
	ok(map[string]any{"target": "off", "debug": false})
	if c := r.lastCfg(); !c.NoDrive8 {
		t.Errorf("off cfg %+v", c)
	}
	r.ok("stop", nil)
	// nothing asked: nothing changed
	ok(map[string]any{"target": "main", "debug": false})
	if c := r.lastCfg(); c.Disk8 != "" || c.NoDrive8 {
		t.Errorf("plain cfg %+v", c)
	}
	r.ok("stop", nil)
}

func TestRunDisk8Errors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	t.Setenv("LC_ALL", "en_US.UTF-8")
	r := newRig(t, opts{files: disk8Files()})
	r.init()
	outside := filepath.Join(t.TempDir(), "x.d64")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		args map[string]any
		want string
	}{
		"both":         {map[string]any{"target": "main", "disk8": "save", "drive8": "none"}, "exclude each other"},
		"bad drive":    {map[string]any{"target": "main", "drive8": "off"}, `"none"`},
		"dotdot":       {map[string]any{"target": "main", "disk8": "../x.d64"}, "disk8"},
		"absolute":     {map[string]any{"target": "main", "disk8": outside}, "disk8"},
		"not an image": {map[string]any{"target": "main", "disk8": "src/main.asm"}, "disk image"},
		"missing":      {map[string]any{"target": "main", "disk8": "build/none.d64"}, "not an existing file"},
		"not a disk":   {map[string]any{"target": "main", "disk8": "keyed"}, "not a disk target"},
		"self":         {map[string]any{"target": "main", "disk8": "main"}, "target that runs"},
		"disk target":  {map[string]any{"target": "save", "disk8": "other"}, "already sits in drive 8"},
		"disk none":    {map[string]any{"target": "save", "drive8": "none"}, "runs from a disk"},
		"long":         {map[string]any{"target": "main", "disk8": strings.Repeat("a", 600) + ".d64"}, "disk8"},
	} {
		_, isErr, text := r.tool("run", c.args)
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s: %v %q", name, isErr, text)
		}
	}
}

// The same disk as the disk target that runs is no clash.
func TestRunDisk8SameDisk(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: disk8Files()})
	r.init()
	got := r.ok("run", map[string]any{"target": "save", "debug": false, "disk8": "build/save.d64"})
	<-r.sessions
	if got["started"] != true {
		t.Fatalf("run %v", got)
	}
}
