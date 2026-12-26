package mcp

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"pagezero/internal/debugger"
)

func TestPrgHolds(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.prg")
	if err := os.WriteFile(p, []byte{0x01, 0x08, 1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	if !prgHolds(p, 0x0801, []byte{1, 2, 3}) {
		t.Error("same text")
	}
	for name, c := range map[string]struct {
		start int
		text  []byte
	}{"load": {0x1001, []byte{1, 2, 3}}, "length": {0x0801, []byte{1, 2}}, "bytes": {0x0801, []byte{1, 2, 4}}} {
		if prgHolds(p, c.start, c.text) {
			t.Errorf("%s matched", name)
		}
	}
	if prgHolds(filepath.Join(t.TempDir(), "none.prg"), 0x0801, []byte{1}) {
		t.Error("missing file")
	}
}

// A disk or assembler run that chains to another BASIC program: the stop
// names the target whose build output is in memory, with its line.
func TestPauseNamesChainedBasicTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: asmFirst()})
	r.init()
	if b := r.ok("build", map[string]any{"target": "main"}); b["built"] != true && b["ok"] != true {
		t.Fatalf("build %v", b)
	}
	prg, err := os.ReadFile(filepath.Join(r.root, "build", "main.prg"))
	if err != nil {
		t.Fatal(err)
	}
	if run := r.ok("run", map[string]any{"target": "mapdraw"}); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	text := prg[2:]
	copy(r.dbg.Mem[0x0801:], text)
	end := 0x0801 + len(text)
	r.dbg.Mem[0x2B], r.dbg.Mem[0x2C] = 0x01, 0x08
	r.dbg.Mem[0x2D], r.dbg.Mem[0x2E] = byte(end), byte(end>>8)
	r.dbg.Mem[0x39], r.dbg.Mem[0x3A] = 0x0A, 0x00 // the first line of the listing
	r.dbg.StopAt(0xA7E4, debugger.ReasonPause, "", 0)
	st := r.ok("pause", nil)
	if st["basic_target"] != "main" {
		t.Fatalf("no match: %v", st)
	}
	if st["file"] == nil || st["basic_line"] == nil {
		t.Errorf("no line: %v", st)
	}
	// other text in memory: no match
	r.dbg.Mem[0x0801+len(text)/2] ^= 0xFF
	r.dbg.StopAt(0xA7E4, debugger.ReasonPause, "", 0)
	if st := r.ok("pause", nil); st["basic_target"] != nil {
		t.Errorf("changed text matched: %v", st)
	}
}
