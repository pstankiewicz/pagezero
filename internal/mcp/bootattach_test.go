package mcp

import (
	"runtime"
	"strings"
	"testing"
)

func bootAttachFiles() map[string]string {
	return map[string]string{
		"pagezero.toml": `name = "demo"
[[targets]]
name = "main"
sources = ["src/main.asm"]
[[targets]]
name = "game"
output = "build/game.d64"
programs = [{ target = "main", name = "game" }]
`,
		"src/main.asm": "* = $0801\n        lda #1\n        rts\n",
	}
}

func TestRunBootAttach(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: bootAttachFiles(), typeGuest: true})
	r.init()
	got := r.ok("run", map[string]any{"target": "game", "boot": "attach", "type_after_boot": "load\"game\",8\r{stop}"})
	if got["started"] != true || got["boot"] != "attach" || got["autostart"] != "none" || got["debug"] != false {
		t.Fatalf("run %v", got)
	}
	cfg := r.lastCfg()
	if !strings.HasSuffix(cfg.Disk8, "game.d64") {
		t.Errorf("Disk8 = %q", cfg.Disk8)
	}
	r.cfgMu.Lock()
	typed := append([]string(nil), r.typed...)
	r.cfgMu.Unlock()
	if len(typed) != 1 || typed[0] != "ready.|LOAD\"GAME\",8\r\x03" {
		t.Errorf("typed %q", typed)
	}
}

func TestRunBootAttachNoKeys(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: bootAttachFiles(), typeGuest: true})
	r.init()
	got := r.ok("run", map[string]any{"target": "game", "boot": "attach"})
	if got["started"] != true || got["typed_keys"] != nil {
		t.Fatalf("run %v", got)
	}
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	if len(r.typed) != 1 || r.typed[0] != "ready.|" {
		t.Errorf("typed %q", r.typed)
	}
}

func TestRunBootAttachErrors(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: bootAttachFiles(), typeGuest: true})
	r.init()
	for name, c := range map[string]struct {
		args map[string]any
		want string
	}{
		"bad boot":      {map[string]any{"target": "game", "boot": "tape"}, "autostart"},
		"keys alone":    {map[string]any{"target": "game", "type_after_boot": "x"}, "needs boot"},
		"not a disk":    {map[string]any{"target": "main", "boot": "attach"}, "disk image"},
		"debug":         {map[string]any{"target": "game", "boot": "attach", "debug": true}, "nothing to debug"},
		"bad key":       {map[string]any{"target": "game", "boot": "attach", "type_after_boot": "{nokey}"}, "type_after_boot"},
		"unclosed":      {map[string]any{"target": "game", "boot": "attach", "type_after_boot": "{stop"}, "no closing"},
		"too long":      {map[string]any{"target": "game", "boot": "attach", "type_after_boot": strings.Repeat("a", maxTypeText+1)}, "at most"},
		"too long keys": {map[string]any{"target": "game", "boot": "attach", "type_after_boot": strings.Repeat("{clr}", 300)}, "at most"},
		"too many":      {map[string]any{"target": "game", "boot": "attach", "type_after_boot": strings.Repeat("a", 600)}, "more than"},
	} {
		_, isErr, text := r.tool("run", c.args)
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s: %v %q", name, isErr, text)
		}
	}
	r.cfgMu.Lock()
	defer r.cfgMu.Unlock()
	if len(r.cfgs) != 0 || len(r.typed) != 0 {
		t.Errorf("an emulator was started: %d %v", len(r.cfgs), r.typed)
	}
}
