package debugger

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// countPRG stores to $C000 and $C001 exactly 100 times each and never to
// $C002, then spins at $081A:
//
//	$080D  ldx #0
//	$080F  stx $c000
//	$0812  sta $c001
//	$0815  inx
//	$0816  cpx #100
//	$0818  bne $080f
//	$081A  jmp $081a
var countPRG = []byte{
	0x01, 0x08,
	0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '1', 0x00, 0x00, 0x00,
	0xA2, 0x00, // 080D
	0x8E, 0x00, 0xC0, // 080F
	0x8D, 0x01, 0xC0, // 0812
	0xE8,       // 0815
	0xE0, 0x64, // 0816
	0xD0, 0xF5, // 0818
	0x4C, 0x1A, 0x08, // 081A
}

// TestRealWriteCount counts the stores of a tiny program exactly, with
// non-stopping store checkpoints, and leaves no checkpoint behind.
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/debugger/ -run RealWriteCount -v
func TestRealWriteCount(t *testing.T) {
	e := startReal(t, Options{})
	ctx := e.ctx()
	prg := filepath.Join(t.TempDir(), "count.prg")
	if err := os.WriteFile(prg, countPRG, 0o600); err != nil {
		t.Fatal(err)
	}
	e.must(e.dbg.Autostart(ctx, prg, AutostartOptions{StartAddr: addrStart, HasStartAddr: true, StopAtStart: true}))
	e.stop(addrStart, ReasonStart)
	e.must(e.dbg.StartWriteCount(ctx, 0xC000, 0xC003))
	if _, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x081A}); err != nil {
		t.Fatal(err)
	}
	e.must(e.dbg.Continue(ctx))
	// The checkpoints do not stop the program: the next stop is the breakpoint.
	e.stop(0x081A, ReasonBreakpoint)
	wc, err := e.dbg.WriteCounts(ctx)
	e.must(err)
	if wc == nil || wc.Start != 0xC000 || len(wc.Counts) != 4 ||
		wc.Counts[0] != 100 || wc.Counts[1] != 100 || wc.Counts[2] != 0 || wc.Counts[3] != 0 {
		t.Fatalf("counts %+v", wc)
	}
	// The count stays exact while the program spins and is read again.
	e.must(e.dbg.Continue(ctx))
	time.Sleep(200 * time.Millisecond)
	wc, err = e.dbg.WriteCounts(ctx)
	e.must(err)
	if wc.Counts[0] != 100 {
		t.Fatalf("second read %+v", wc)
	}
	out, err := e.dbg.StopWriteCount(ctx)
	e.must(err)
	if out == nil || out.Counts[1] != 100 {
		t.Fatalf("final counts %+v", out)
	}
	// Nothing of the count is left in VICE.
	cps, err := e.dbg.client().CheckpointList(ctx)
	e.must(err)
	for _, cp := range cps {
		if cp.Start >= 0xC000 && cp.Start <= 0xC003 {
			t.Errorf("checkpoint left: %+v", cp)
		}
	}
}
