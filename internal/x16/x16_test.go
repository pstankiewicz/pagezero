package x16

import "testing"

// Every register has its eight bits covered by fields, once each, and sits
// at its chip's base plus its index.
func TestRegisterBits(t *testing.T) {
	n := 0
	for _, c := range Chips() {
		for i := range c.Regs {
			r := &c.Regs[i]
			n++
			if r.Addr != c.Base+uint16(i) || r.Name == "" || r.Desc == "" {
				t.Errorf("%s register %d: %+v", c.Name, i, r)
			}
			var seen [8]int
			for _, f := range r.Fields {
				if f.Values != nil && len(f.Values) != 1<<f.Width {
					t.Errorf("%s %s %s: %d values for %d bits", c.Name, r.Name, f.Name, len(f.Values), f.Width)
				}
				for b := f.Shift; b < f.Shift+f.Width; b++ {
					seen[b]++
				}
			}
			for b, k := range seen {
				if k != 1 {
					t.Errorf("%s %s: bit %d covered %d times", c.Name, r.Name, b, k)
				}
			}
		}
	}
	if n != 16+16+32+2+16 {
		t.Errorf("%d registers", n)
	}
	if _, r := Find(0x9F22); r == nil || r.Name != "ADDRx_H" || r.Decode(0x10)[0].Text != "1" {
		t.Errorf("$9F22: %+v", r)
	}
	if _, r := Find(0x9F29); r == nil || r.Decode(0x21)[6].Text != "VGA" {
		t.Errorf("$9F29: %+v", r.Decode(0x21))
	}
	if c, _ := Find(0x9F50); c != nil {
		t.Errorf("$9F50 is in %s", c.Name)
	}
}

func TestKernalCalls(t *testing.T) {
	seen := map[uint16]bool{}
	var last uint16
	for _, k := range KernalCalls {
		if k.Addr < 0xFEA8 || k.Addr > 0xFFF3 || seen[k.Addr] || k.Addr <= last && last != 0 {
			t.Errorf("%+v", k)
		}
		seen[k.Addr], last = true, k.Addr
	}
	for addr, name := range map[uint16]string{0xFFD2: "BSOUT", 0xFFCF: "BASIN", 0xFF6E: "JSRFAR", 0xFEE4: "memory_fill", 0xFF5F: "screen_mode"} {
		if n, _ := Describe(addr); n != name {
			t.Errorf("$%04X: %q, want %q", addr, n, name)
		}
	}
	if n, _ := Describe(0x0004); n != "r1L" {
		t.Errorf("$04: %q", n)
	}
	if n, _ := Describe(0x9FBE); n != "EMU_ID1" {
		t.Errorf("$9FBE: %q", n)
	}
}
