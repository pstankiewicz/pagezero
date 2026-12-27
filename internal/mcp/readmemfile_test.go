package mcp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/debugger"
)

// read_memory with path writes the raw bytes under build/ and returns a
// short preview, with the same refusals as the other file writers.
func TestReadMemoryToFile(t *testing.T) {
	r := liveRig(t)
	for i := 0; i < 40; i++ {
		r.dbg.Mem[0xC000+i] = byte(i + 1)
	}
	r.dbg.StopAt(0x0801, debugger.ReasonBreakpoint, "src/main.asm", 2)
	r.ok("wait_stop", map[string]any{"timeout_seconds": 5})
	got := r.ok("read_memory", map[string]any{"address": "$C000", "length": 40, "path": "build/mem.bin"})
	if got["path"] != "build/mem.bin" || got["length"].(float64) != 40 || got["preview"] != "0102030405060708090a0b0c0d0e0f10" {
		t.Fatalf("read_memory path %v", got)
	}
	if _, has := got["hex"]; has {
		t.Fatalf("hex returned: %v", got)
	}
	data, err := os.ReadFile(filepath.Join(r.root, "build", "mem.bin"))
	if err != nil || !bytes.Equal(data, r.dbg.Mem[0xC000:0xC028]) {
		t.Fatalf("file %x %v", data, err)
	}
	args := map[string]any{"address": "$C000", "length": 4, "path": "build/mem.bin"}
	if _, isErr, text := r.tool("read_memory", args); !isErr || !strings.Contains(text, "overwrite") {
		t.Fatalf("overwrite: %v %q", isErr, text)
	}
	args["overwrite"] = true
	r.ok("read_memory", args)
	for _, p := range []string{"mem.bin", "build/mem.txt", "build/../mem.bin", "../build/m.bin", "build/.git/m.bin", "build/m.prg", "build/pagezero.toml"} {
		if _, isErr, _ := r.tool("read_memory", map[string]any{"address": 0xC000, "length": 4, "path": p}); !isErr {
			t.Errorf("accepted %q", p)
		}
	}
}
