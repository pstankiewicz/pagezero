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

func TestTimingConversions(t *testing.T) {
	if got := C64.PAL.ToLines(630); got != 10 {
		t.Errorf("PAL lines %v", got)
	}
	if got := C64.NTSC.ToLines(650); got != 10 {
		t.Errorf("NTSC lines %v", got)
	}
	if got := C64.PAL.ToFrames(312 * 63 * 2); got != 2 {
		t.Errorf("PAL frames %v", got)
	}
	if got := C64.NTSC.ToFrames(263 * 65); got != 1 {
		t.Errorf("NTSC frames %v", got)
	}
	if (Timing{}).ToLines(5) != 0 || (Timing{}).ToFrames(5) != 0 {
		t.Error("an empty timing divides by zero")
	}
}
