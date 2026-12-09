package machine

import (
	"testing"

	c64io "pagezero/internal/c64/io"
	"pagezero/internal/c64/memgfx"
	c64memmap "pagezero/internal/c64/memmap"
)

func TestC64(t *testing.T) {
	p, ok := Get("c64")
	if !ok || p.ViceBinary != "x64sc" || p.ViceModel != "c64" || p.BasicStart != 0x0801 || p.BasicEnd != 0xA000 || !p.Runs {
		t.Fatalf("bad c64 profile: %+v", p)
	}
	if p.ShortName != "C64" || p.ScreenLineChars != 80 || p.BasicDialect != "v2" || p.BasicPointersLo != 0x2B || p.BasicPointersHi != 0x38 {
		t.Fatalf("bad c64 BASIC facts: %+v", p)
	}
	if p.PAL.CyclesPerLine != 63 || p.PAL.Lines != 312 || p.NTSC.CyclesPerLine != 65 || p.NTSC.Lines != 263 {
		t.Fatalf("bad timing: %+v %+v", p.PAL, p.NTSC)
	}
	if p.ViceModelFor(false) != "c64" || p.ViceModelFor(true) != "ntsc" || Plus4.ViceModelFor(true) != "plus4ntsc" {
		t.Fatal("VICE models")
	}
	if p.Timing(false) != p.PAL || p.Timing(true) != p.NTSC {
		t.Fatal("Timing picks the wrong standard")
	}
	if got := p.PAL.CyclesPerFrame(); got != 19656 {
		t.Fatalf("PAL frame = %d", got)
	}
	if _, ok := Get("nope"); ok {
		t.Fatal("unknown machine found")
	}
	if ids := IDs(); len(ids) != 2 || ids[0] != "c64" || ids[1] != "vic20" {
		t.Fatalf("IDs = %v", ids)
	}
	if d := Default(); d.ID != "c64" {
		t.Fatalf("Default = %s", d.ID)
	}
}

// The C64 profile hands out exactly what the C64 packages had before it
// owned them: the same chips, the same memory map and the same modes.
func TestC64OwnsTheC64Data(t *testing.T) {
	chips := c64io.Chips()
	if len(C64.IO) != len(chips) {
		t.Fatalf("IO = %d chips, want %d", len(C64.IO), len(chips))
	}
	for i := range chips {
		if C64.IO[i] != chips[i] {
			t.Errorf("chip %d differs", i)
		}
	}
	for _, a := range []uint16{0x0000, 0x0001, 0xD000, 0xD020, 0xD41F, 0xDC0D, 0xDD00, 0xDE00, 0xFFD2} {
		c1, r1 := c64io.Find(a)
		c2, r2 := C64.IOAt(a)
		if c1 != c2 || r1 != r2 {
			t.Errorf("IOAt($%04X) differs from io.Find", a)
		}
	}
	for a := 0; a < 0x10000; a += 7 {
		n1, d1 := c64memmap.Describe(uint16(a))
		n2, d2 := C64.DescribeAddr(uint16(a))
		if n1 != n2 || d1 != d2 {
			t.Fatalf("DescribeAddr($%04X) differs", a)
		}
	}
	if len(C64.GfxModes) != int(memgfx.NumModes) {
		t.Fatalf("GfxModes = %v", C64.GfxModes)
	}
	// The tab cycles as it did with (mode+1) % NumModes.
	for m := memgfx.Mode(0); m < memgfx.NumModes; m++ {
		if got := C64.NextGfxMode(m); got != (m+1)%memgfx.NumModes {
			t.Errorf("NextGfxMode(%d) = %d", m, got)
		}
	}
	if got := C64.NextGfxMode(memgfx.NumModes + 3); got != memgfx.Chars {
		t.Errorf("unknown mode gives %d", got)
	}
}

func TestSyntaxProfiles(t *testing.T) {
	for _, c := range []struct {
		id, vice, dialect string
		start, end        uint16
		line              int
	}{
		{"plus4", "xplus4", "basic35", 0x1001, 0xFD00, 88},
		{"c128", "x128", "basic7", 0x1C01, 0xFF00, 160},
	} {
		p, ok := Get(c.id)
		if !ok {
			t.Fatalf("%s missing", c.id)
		}
		if p.Runs || p.ViceBinary != c.vice || p.ViceModel != c.id || p.BasicDialect != c.dialect ||
			p.BasicStart != c.start || p.BasicEnd != c.end || p.ScreenLineChars != c.line {
			t.Errorf("bad %s profile: %+v", c.id, p)
		}
		if _, ok := Target(c.id); ok {
			t.Errorf("%s is a target", c.id)
		}
		// A syntax profile models no memory, I/O, memory map or graphics.
		if len(p.IO) != 0 || p.Describe != nil || len(p.GfxModes) != 0 || p.Memory.Size != 0 {
			t.Errorf("%s models more than its BASIC", c.id)
		}
		if n, d := p.DescribeAddr(0xD020); n != "" || d != "" {
			t.Errorf("%s describes $D020", c.id)
		}
		if ch, _ := p.IOAt(0xD020); ch != nil {
			t.Errorf("%s has a chip at $D020", c.id)
		}
		if got := p.NextGfxMode(memgfx.Sprites); got != memgfx.Sprites {
			t.Errorf("%s cycles a graphics mode", c.id)
		}
	}
	if p, ok := Target("c64"); !ok || p.ID != "c64" {
		t.Fatal("c64 is no target")
	}
	if all := All(); len(all) != 4 || all[0].ID != "c128" || all[1].ID != "c64" || all[2].ID != "plus4" || all[3].ID != "vic20" {
		t.Fatalf("All = %v", all)
	}
}

func TestForBasicStart(t *testing.T) {
	for addr, want := range map[uint16]string{0x1001: "plus4", 0x1C01: "c128", 0x4001: "c128", 0x0801: "", 0x2001: "", 0: ""} {
		p, ok := ForBasicStart(addr)
		if ok != (want != "") || p.ID != want {
			t.Errorf("ForBasicStart($%04X) = %q %v, want %q", addr, p.ID, ok, want)
		}
	}
	if !C64.IsBasicStart(0x0801) || C64.IsBasicStart(0x1001) || (Profile{}).IsBasicStart(0) {
		t.Error("IsBasicStart")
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
