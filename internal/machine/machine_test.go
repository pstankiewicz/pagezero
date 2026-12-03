package machine

import "testing"

func TestC64(t *testing.T) {
	p, ok := Get("c64")
	if !ok || p.ViceBinary != "x64sc" || p.BasicStart != 0x0801 {
		t.Fatalf("bad c64 profile: %+v", p)
	}
	if p.PAL.CyclesPerLine != 63 || p.PAL.Lines != 312 || p.NTSC.CyclesPerLine != 65 || p.NTSC.Lines != 263 {
		t.Fatalf("bad timing: %+v %+v", p.PAL, p.NTSC)
	}
	if got := p.PAL.CyclesPerFrame(); got != 19656 {
		t.Fatalf("PAL frame = %d", got)
	}
	if _, ok := Get("nope"); ok {
		t.Fatal("unknown machine found")
	}
	if ids := IDs(); len(ids) != 1 || ids[0] != "c64" {
		t.Fatalf("IDs = %v", ids)
	}
}
