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
		"both":    {[]any{map[string]any{"file": "a.prg", "target": "lib"}}, "exactly one of target, file and address"},
		"none":    {[]any{map[string]any{}}, "exactly one of target, file and address"},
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

func TestRunPreloadBytes(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8") // the texts follow the system language
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: preloadFiles()})
	r.init()
	item := map[string]any{"address": 0xCF2D, "bytes": "46 32"}
	if got := r.ok("run", map[string]any{"target": "main", "preload": []any{item}}); got["started"] != true {
		t.Fatalf("run %v", got)
	}
	if b := r.dbg.Mem[0xCF2D:0xCF2F]; b[0] != 0x46 || b[1] != 0x32 {
		t.Errorf("memory at $CF2D: %v", b)
	}
	r.ok("stop", nil)
	// The address may be a string and the bytes may be one group, as in write_memory.
	item = map[string]any{"address": "$CF2D", "bytes": "4632"}
	if got := r.ok("run", map[string]any{"target": "main", "preload": []any{item}}); got["started"] != true {
		t.Fatalf("run %v", got)
	}
	if b := r.dbg.Mem[0xCF2D:0xCF2F]; b[0] != 0x46 || b[1] != 0x32 {
		t.Errorf("memory at $CF2D from strings: %v", b)
	}
	r.ok("stop", nil)
	for name, c := range map[string]struct {
		item map[string]any
		want string
	}{
		"bytes alone":   {map[string]any{"bytes": "01"}, "go together"},
		"address alone": {map[string]any{"address": 1}, "go together"},
		"with target":   {map[string]any{"address": 1, "bytes": "01", "target": "lib"}, "exactly one of"},
		"bad byte":      {map[string]any{"address": 1, "bytes": "1"}, "is not whole bytes"},
		"reserved":      {map[string]any{"address": "$C6", "bytes": "01"}, "needs to start the program"},
		"bad address":   {map[string]any{"address": "$10000", "bytes": "01"}, "preload[0]"},
		"wrap":          {map[string]any{"address": 0xFFFF, "bytes": "01 02"}, "runs past $FFFF"},
		"io":            {map[string]any{"address": 0xD020, "bytes": "01"}, "I/O area"},
		"too many":      {map[string]any{"address": 0x1000, "bytes": strings.Repeat("00 ", 4097)}, "limit per item"},
		"overlap":       {map[string]any{"address": 0x0801, "bytes": "01"}, "overlaps the program"},
	} {
		_, isErr, text := r.tool("run", map[string]any{"target": "main", "preload": []any{c.item}})
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s: %v %q (want %q)", name, isErr, text, c.want)
		}
		r.ok("stop", nil)
	}
}
