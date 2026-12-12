package machine

import "testing"

// The values were read from a real xvic 3.10 (TXTTAB, MEMSIZ, HIBASE and
// $9002 after a reset with each -memory value).
func TestVIC20Expansions(t *testing.T) {
	for _, c := range []struct {
		exp, vice          string
		start, end, screen uint16
		nomem              [][2]uint32
	}{
		{"none", "none", 0x1001, 0x1E00, 0x1E00, [][2]uint32{{0x0400, 0x1000}, {0x2000, 0x8000}, {0xA000, 0xC000}}},
		{"3k", "3k", 0x0401, 0x1E00, 0x1E00, [][2]uint32{{0x2000, 0x8000}, {0xA000, 0xC000}}},
		{"8k", "8k", 0x1201, 0x4000, 0x1000, [][2]uint32{{0x0400, 0x1000}, {0x4000, 0x8000}, {0xA000, 0xC000}}},
		{"16k", "16k", 0x1201, 0x6000, 0x1000, [][2]uint32{{0x0400, 0x1000}, {0x6000, 0x8000}, {0xA000, 0xC000}}},
		{"24k", "24k", 0x1201, 0x8000, 0x1000, [][2]uint32{{0x0400, 0x1000}, {0xA000, 0xC000}}},
		{"32k", "1,2,3,5", 0x1201, 0x8000, 0x1000, [][2]uint32{{0x0400, 0x1000}}},
	} {
		p, ok := VIC20For(c.exp)
		if !ok {
			t.Fatalf("%s: not known", c.exp)
		}
		if p.ID != "vic20" || !p.Runs || p.ViceBinary != "xvic" || p.ViceMemory != c.vice || p.Expansion != c.exp {
			t.Errorf("%s: %+v", c.exp, p)
		}
		if p.BasicStart != c.start || p.BasicEnd != c.end || p.Memory.ScreenDefault != uint32(c.screen) {
			t.Errorf("%s: BASIC $%04X-$%04X screen $%04X", c.exp, p.BasicStart, p.BasicEnd, p.Memory.ScreenDefault)
		}
		if p.ViceModelFor(false) != "vic20pal" || p.ViceModelFor(true) != "vic20ntsc" {
			t.Errorf("%s: models", c.exp)
		}
		if !p.Memory.Fixed || p.Memory.PortMask != 0 || p.Memory.VICBanks != 0 || len(p.GfxModes) != 0 {
			t.Errorf("%s: memory model %+v", c.exp, p.Memory)
		}
		var got [][2]uint32
		prev := uint32(0)
		for _, r := range p.Memory.ROMs {
			if r.Start < prev || r.End <= r.Start || !r.VisibleAt(0, 0) {
				t.Errorf("%s: bad area %+v", c.exp, r)
			}
			prev = r.Start
			if r.ID == "nomem" {
				got = append(got, [2]uint32{r.Start, r.End})
			}
		}
		if len(got) != len(c.nomem) {
			t.Fatalf("%s: no-memory areas %v, want %v", c.exp, got, c.nomem)
		}
		for i := range got {
			if got[i] != c.nomem[i] {
				t.Errorf("%s: no-memory areas %v, want %v", c.exp, got, c.nomem)
			}
		}
		// The screen is reserved where the KERNAL puts it.
		found := false
		for _, r := range p.Memory.Reserved {
			if r.ID == "screen" && r.Start == uint32(c.screen) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: screen not reserved", c.exp)
		}
		// BASIC never runs into memory that is not there.
		for _, r := range p.Memory.ROMs {
			if uint32(p.BasicStart) < r.End && r.Start < uint32(p.BasicEnd) {
				t.Errorf("%s: BASIC area overlaps %s", c.exp, r.ID)
			}
		}
		if q, ok := TargetFor("vic20", c.exp); !ok || q.BasicStart != p.BasicStart {
			t.Errorf("TargetFor vic20 %s", c.exp)
		}
	}
	for _, bad := range []string{"4k", "NONE", "8K", "all", " 8k", "1,2,3,5", "-memory"} {
		if _, ok := VIC20For(bad); ok {
			t.Errorf("VIC20For(%q) accepted", bad)
		}
		if _, ok := TargetFor("vic20", bad); ok {
			t.Errorf("TargetFor(vic20, %q) accepted", bad)
		}
	}
	if p, ok := VIC20For(""); !ok || p.Expansion != "none" {
		t.Error("an empty expansion is not the unexpanded machine")
	}
	if _, ok := TargetFor("c64", "8k"); ok {
		t.Error("the C64 takes an expansion")
	}
	if p, ok := TargetFor("c64", ""); !ok || !p.IsC64() {
		t.Error("TargetFor c64")
	}
	if _, ok := TargetFor("plus4", "3k"); ok {
		t.Error("the Plus/4 takes a VIC-20 expansion")
	}
	if e := Expansions("vic20"); len(e) != 6 || e[0] != "none" || e[5] != "32k" {
		t.Errorf("Expansions = %v", e)
	}
	if Expansions("c64") != nil {
		t.Error("the C64 has expansions")
	}
	if VIC20.IsC64() || !C64.IsC64() {
		t.Error("IsC64")
	}
}

func TestVIC20IOAndMap(t *testing.T) {
	p := VIC20
	for addr, want := range map[uint16]string{0x900F: "VICCRF", 0x9000: "VICCR0", 0x9110: "VIA1PB", 0x912E: "VIA2IER", 0x911F: "VIA1PA2"} {
		c, r := p.IOAt(addr)
		if c == nil || r == nil || r.Name != want || r.Addr != addr {
			t.Errorf("IOAt($%04X) = %v %v, want %s", addr, c, r, want)
		}
	}
	if c, _ := p.IOAt(0xD020); c != nil {
		t.Error("the VIC-20 has a chip at $D020")
	}
	for addr, want := range map[uint16]string{
		0x002B: "TXTTAB", 0x0288: "HIBASE", 0xFFD2: "CHROUT", 0x900F: "VICCRF",
		0x1E00: "screen", 0x1001: "BASIC RAM", 0x1000: "BASIC start", 0x2000: "no memory",
		0x8000: "character ROM", 0x9600: "colour RAM", 0xC000: "BASIC ROM", 0xE000: "KERNAL ROM",
		0xA000: "cartridge",
	} {
		if n, d := p.DescribeAddr(addr); n != want || d == "" {
			t.Errorf("DescribeAddr($%04X) = %q %q, want %q", addr, n, d, want)
		}
	}
	p8, _ := VIC20For("8k")
	for addr, want := range map[uint16]string{0x1000: "screen", 0x1201: "BASIC RAM", 0x2000: "BASIC RAM", 0x9400: "colour RAM", 0x0400: "no memory"} {
		if n, _ := p8.DescribeAddr(addr); n != want {
			t.Errorf("8k: DescribeAddr($%04X) = %q, want %q", addr, n, want)
		}
	}
	p32, _ := VIC20For("32k")
	if n, _ := p32.DescribeAddr(0xA000); n != "RAM block 5" {
		t.Errorf("32k: $A000 is %q", n)
	}
	for a := 0; a < 0x10000; a++ {
		if n, _ := p32.DescribeAddr(uint16(a)); n == "" {
			t.Fatalf("$%04X has no name", a)
		}
	}
}

func TestVIC20Timing(t *testing.T) {
	if f := VIC20.PAL.CyclesPerFrame(); f != 22152 {
		t.Errorf("PAL frame = %d", f)
	}
	if f := VIC20.NTSC.CyclesPerFrame(); f != 16965 {
		t.Errorf("NTSC frame = %d", f)
	}
	if VIC20.PAL.BadlineFreeCycles() != 71 {
		t.Error("the VIC-20 has badlines")
	}
	// $1001 stays the Plus/4's for BASIC 3.5 programs: a runnable profile
	// is never a syntax profile.
	if p, ok := ForBasicStart(0x1001); !ok || p.ID != "plus4" {
		t.Errorf("ForBasicStart($1001) = %s", p.ID)
	}
}
