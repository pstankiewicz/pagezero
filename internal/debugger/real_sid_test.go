package debugger

import (
	"os"
	"testing"
)

// sidPRG writes some SID registers and loops at $0826:
//
//	10 SYS2061
//	$080D  lda #$12 : sta $d400   freq lo
//	       lda #$34 : sta $d401   freq hi
//	       lda #$41 : sta $d404   pulse + gate
//	       lda #$0f : sta $d418   volume
//	       lda #$a5 : sta $d417   resonance and routing
//	$0826  jmp $0826
var sidPRG = []byte{
	0x01, 0x08,
	0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '1', 0x00, 0x00, 0x00,
	0xA9, 0x12, 0x8D, 0x00, 0xD4,
	0xA9, 0x34, 0x8D, 0x01, 0xD4,
	0xA9, 0x41, 0x8D, 0x04, 0xD4,
	0xA9, 0x0F, 0x8D, 0x18, 0xD4,
	0xA9, 0xA5, 0x8D, 0x17, 0xD4,
	0x4C, 0x26, 0x08,
}

// What VICE's monitor gives for the write-only SID registers: the value
// last written (VICE 3.10 keeps it), which is what the SID registers view of a
// stopped program shows (see docs/music.md).
func TestRealSIDRegistersFromTheMonitor(t *testing.T) {
	e := startReal(t, Options{})
	if err := os.WriteFile(e.prg, sidPRG, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := e.ctx()
	_, err := e.dbg.AddBreakpoint(ctx, BreakpointSpec{Addr: 0x0826})
	e.must(err)
	e.must(e.dbg.Autostart(ctx, e.prg, AutostartOptions{StartAddr: 0x080D, HasStartAddr: true}))
	e.stop(0x0826, ReasonBreakpoint)
	for _, bank := range []string{BankIO, BankCPU} {
		mv, err := e.dbg.ReadMemory(ctx, bank, 0xD400, 0x1D)
		e.must(err)
		want := map[int]byte{0: 0x12, 1: 0x34, 4: 0x41, 0x17: 0xA5, 0x18: 0x0F}
		for off, v := range want {
			if mv.Data[off] != v {
				t.Errorf("bank %v: register %02X reads %02X, want %02X", bank, off, mv.Data[off], v)
			}
		}
	}
}
