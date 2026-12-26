package mcp

import (
	"context"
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
	// pause is a control tool: it runs beside the tool in the slot and never
	// builds a target for the match (audit 74, R5).
	if st := r.ok("pause", nil); st["basic_target"] != nil {
		t.Fatalf("pause built a target to match: %v", st)
	}
	st := r.ok("wait_stop", map[string]any{"timeout_seconds": 5})
	if st["basic_target"] != "main" {
		t.Fatalf("no match: %v", st)
	}
	if st["file"] == nil || st["basic_line"] == nil {
		t.Errorf("no line: %v", st)
	}
	// the match is cached now, so pause gives it too
	if st := r.ok("pause", nil); st["basic_target"] != "main" {
		t.Errorf("pause without the cached match: %v", st)
	}
	// other text in memory: no match
	r.dbg.Mem[0x0801+len(text)/2] ^= 0xFF
	r.dbg.StopAt(0xA7E4, debugger.ReasonPause, "", 0)
	if st := r.ok("pause", nil); st["basic_target"] != nil {
		t.Errorf("changed text matched: %v", st)
	}
}

// The first page of the text decides whether any target can match, so the
// rest is not read at every stop (audit 74, R8).
func TestChainCandidate(t *testing.T) {
	r := newRig(t, opts{files: asmFirst()})
	r.init()
	r.ok("build", map[string]any{"target": "main"})
	prg, err := os.ReadFile(filepath.Join(r.root, "build", "main.prg"))
	if err != nil {
		t.Fatal(err)
	}
	text := prg[2:]
	ctx := context.Background()
	head := text[:min(len(text), chainHead)]
	if !r.srv.chainCandidate(ctx, 0x0801, len(text), head) {
		t.Error("the output itself is not a candidate")
	}
	bad := append([]byte(nil), head...)
	bad[len(bad)-1] ^= 0xFF
	for name, c := range map[string]struct {
		start, n int
		head     []byte
	}{"head": {0x0801, len(text), bad}, "size": {0x0801, len(text) + 1, head}, "load": {0x1001, len(text), head}} {
		if r.srv.chainCandidate(ctx, c.start, c.n, c.head) {
			t.Errorf("%s: candidate", name)
		}
	}
}

// The target of the last run is read and written under cmu.
func TestRanTargetIsGuarded(t *testing.T) {
	r := newRig(t, opts{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 1000; i++ {
			r.srv.setRanTarget("main")
		}
	}()
	for i := 0; i < 1000; i++ {
		_ = r.srv.ranTargetNow()
	}
	<-done
}
