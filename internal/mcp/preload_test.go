package mcp

import (
	"runtime"
	"strings"
	"testing"
)

const preloadTOML = `name = "demo"
[[targets]]
name = "main"
sources = ["src/main.asm"]
[[targets]]
name = "lib"
sources = ["src/lib.asm"]
[[targets]]
name = "clash"
sources = ["src/clash.asm"]
`

func preloadFiles() map[string]string {
	return map[string]string{
		"pagezero.toml": preloadTOML,
		"src/main.asm":  "* = $0801\n        lda #1\n        rts\n",
		"src/lib.asm":   "* = $c200\n        lda #1\n        rts\n",
		"src/clash.asm": "* = $0801\n        lda #9\n        rts\n",
	}
}

func TestRunPreloadLoadsTargetBeforeStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: preloadFiles()})
	r.init()
	got := r.ok("run", map[string]any{"target": "main", "preload": []any{map[string]any{"target": "lib"}}})
	if got["started"] != true {
		t.Fatalf("run %v", got)
	}
	b := r.dbg.Mem[0xC200:0xC204]
	if b[0] != 0xA9 || b[1] != 1 {
		t.Errorf("memory at $C200: %v", b)
	}
}

func TestRunPreloadErrors(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8") // the texts follow the system language
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: preloadFiles()})
	r.init()
	for name, c := range map[string]struct {
		items []any
		want  string
	}{
		"unknown": {[]any{map[string]any{"target": "nope"}}, "does not exist"},
		"self":    {[]any{map[string]any{"target": "main"}}, "cannot preload itself"},
		"escape":  {[]any{map[string]any{"file": "../x.prg"}}, "not a path inside the project"},
		"both":    {[]any{map[string]any{"file": "a.prg", "target": "lib"}}, "exactly one of target and file"},
		"none":    {[]any{map[string]any{}}, "exactly one of target and file"},
		"overlap": {[]any{map[string]any{"target": "clash"}}, "overlaps the program"},
		"notprg":  {[]any{map[string]any{"file": "src/lib.asm"}}, "only .prg files"},
	} {
		_, isErr, text := r.tool("run", map[string]any{"target": "main", "preload": c.items})
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s: %v %q (want %q)", name, isErr, text, c.want)
		}
		r.ok("stop", nil)
	}
	big := make([]any, 9)
	for i := range big {
		big[i] = map[string]any{"target": "lib"}
	}
	if _, isErr, text := r.tool("run", map[string]any{"target": "main", "preload": big}); !isErr {
		t.Errorf("nine items: %q", text)
	}
}

func TestRunPreloadFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	files := preloadFiles()
	files["data/font.prg"] = "\x00\xc4\x07\x08\x09"
	r := newRig(t, opts{files: files})
	r.init()
	if got := r.ok("run", map[string]any{"target": "main", "preload": []any{map[string]any{"file": "data/font.prg"}}}); got["started"] != true {
		t.Fatalf("run %v", got)
	}
	b := r.dbg.Mem[0xC400:0xC402]
	if b[0] != 7 || b[1] != 8 {
		t.Errorf("memory at $C400: %v", b)
	}
}
