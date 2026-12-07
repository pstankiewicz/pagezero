package ide

import (
	"context"
	"slices"
	"testing"

	"pagezero/internal/c64/io"
	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/machine"
)

// The I/O panel reads the chips of the machine's profile; for the C64 that
// is the same reads, in the same order, as the fixed table it replaced: the
// port from the registers, then $D000+$2F, $D400+$1D, $DC00+16, $DD00+16.
func TestFetchIOFollowsTheProfile(t *testing.T) {
	fake := idetest.New()
	fake.Mem[0xD020] = 0x0E
	d := newDebug(fake, &Breakpoints{}, nil, false, nil)
	if d.mach.ID != machine.Default().ID {
		t.Fatalf("debug machine %q", d.mach.ID)
	}
	snap := &Snapshot{}
	snap.Regs.Port0, snap.Regs.Port1 = 0x2F, 0x37
	d.fetchIO(context.Background(), snap)
	want := []string{
		"ReadMemory " + debugger.BankIO + " d000 47",
		"ReadMemory " + debugger.BankIO + " d400 29",
		"ReadMemory " + debugger.BankIO + " dc00 16",
		"ReadMemory " + debugger.BankIO + " dd00 16",
	}
	if got := fake.Calls(); !slices.Equal(got, want) {
		t.Fatalf("reads %v, want %v", got, want)
	}
	chips := []*io.Chip{io.Port, io.VIC, io.SID, io.CIA1, io.CIA2}
	if len(snap.IO) != len(chips) {
		t.Fatalf("%d chips", len(snap.IO))
	}
	for i, c := range chips {
		if snap.IO[i].Chip != c || len(snap.IO[i].Data) != len(c.Regs) {
			t.Errorf("chip %d: %s with %d bytes", i, snap.IO[i].Chip.Name, len(snap.IO[i].Data))
		}
	}
	if snap.IO[0].Data[0] != 0x2F || snap.IO[0].Data[1] != 0x37 || snap.IO[1].Data[0x20] != 0x0E {
		t.Errorf("data %v %v", snap.IO[0].Data, snap.IO[1].Data[0x20])
	}
}
