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
	if ids := IDs(); len(ids) != 6 || ids[0] != "c128" || ids[1] != "c64" || ids[2] != "mega65" || ids[3] != "plus4" || ids[4] != "vic20" || ids[5] != "x16" {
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

// The Plus/4 and the C128 are targets with their own BASIC, memory model,
// I/O chips and memory map; none of it is the C64's.
func TestPlus4AndC128Profiles(t *testing.T) {
	for _, c := range []struct {
		id, vice, dialect string
		start, end        uint16
		line              int
		reg               uint16 // a register of the machine
		regName           string
		screen            uint32
	}{
		{"plus4", "xplus4", "basic35", 0x1001, 0xFD00, 88, 0xFF19, "EXTCOL", 0x0C00},
		{"c128", "x128", "basic7", 0x1C01, 0xFF00, 160, 0xD500, "CR", 0x0400},
	} {
		p, ok := Target(c.id)
		if !ok {
			t.Fatalf("%s is no target", c.id)
		}
		if !p.Runs || p.IsC64() || p.ViceBinary != c.vice || p.ViceModel != c.id || p.BasicDialect != c.dialect ||
			p.BasicStart != c.start || p.BasicEnd != c.end || p.ScreenLineChars != c.line || p.Memory.ScreenDefault != c.screen {
			t.Errorf("bad %s profile: %+v", c.id, p)
		}
		if p2, ok := TargetFor(c.id, ""); !ok || p2.ID != c.id {
			t.Errorf("TargetFor %s", c.id)
		}
		if _, ok := TargetFor(c.id, "8k"); ok {
			t.Errorf("%s takes an expansion", c.id)
		}
		if _, r := p.IOAt(c.reg); r == nil || r.Name != c.regName {
			t.Errorf("%s: register at $%04X = %+v", c.id, c.reg, r)
		}
		if n, _ := p.DescribeAddr(c.reg); n != c.regName {
			t.Errorf("%s describes $%04X as %q", c.id, c.reg, n)
		}
		if n, _ := p.DescribeAddr(0xFFD2); n != "CHROUT" {
			t.Errorf("%s:  is %q", c.id, n)
		}
		// No graphics modes of the C64's VIC-II in the Graphics tab, no
		// processor port banking in the memory map.
		if len(p.GfxModes) != 0 || p.Memory.PortMask != 0 || p.Memory.Size != 0x10000 {
			t.Errorf("%s: modes %v port mask %d", c.id, p.GfxModes, p.Memory.PortMask)
		}
		if got := p.NextGfxMode(memgfx.Sprites); got != memgfx.Sprites {
			t.Errorf("%s cycles a graphics mode", c.id)
		}
	}
	// The Plus/4 has no VIC-II:  is in its KERNAL ROM's character set.
	if ch, _ := Plus4.IOAt(0xD020); ch != nil {
		t.Errorf("plus4 has a chip at : %s", ch.Name)
	}
	if n, _ := Plus4.DescribeAddr(0xD020); n != "character ROM" {
		t.Errorf("plus4  = %q", n)
	}
	// The C128's VIC-IIe has the VIC-II's registers and two more; its SID
	// stops repeating at , where the MMU begins.
	if ch, r := C128.IOAt(0xD020); ch == nil || r.Name != "EXTCOL" {
		t.Error("c128 ")
	}
	if _, r := C128.IOAt(0xD030); r == nil || r.Name != "CLKRATE" {
		t.Error("c128 ")
	}
	if ch, _ := C128.IOAt(0xD500); ch == nil || ch.Name != "MMU" {
		t.Error("c128  is not the MMU")
	}
	if _, r := C128.IOAt(0xD601); r == nil || r.Name != "VDCDAT" {
		t.Error("c128 ")
	}
	if _, r := C128.IOAt(0xFF00); r == nil || r.Name != "CR" {
		t.Error("c128 ")
	}
	if len(C128.ViceArgs) != 1 || C128.ViceArgs[0] != "+go64" || len(Plus4.ViceArgs) != 0 {
		t.Errorf("vice args %v %v", C128.ViceArgs, Plus4.ViceArgs)
	}
	if p, ok := Target("c64"); !ok || p.ID != "c64" {
		t.Fatal("c64 is no target")
	}
	if all := All(); len(all) != 6 || all[0].ID != "c128" || all[1].ID != "c64" || all[2].ID != "mega65" || all[3].ID != "plus4" || all[4].ID != "vic20" || all[5].ID != "x16" {
		t.Fatalf("All = %v", all)
	}
}

func TestForBasicStart(t *testing.T) {
	for addr, want := range map[uint16]string{0x1001: "plus4", 0x1C01: "c128", 0x4001: "c128", 0x0801: "", 0x2001: "mega65", 0: ""} {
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
