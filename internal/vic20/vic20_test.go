package vic20

import "testing"

func TestChips(t *testing.T) {
	names := map[string]bool{}
	for _, c := range Chips() {
		if len(c.Regs) != 16 || c.Last-c.Base != 15 {
			t.Fatalf("%s: %d registers over $%04X-$%04X", c.Name, len(c.Regs), c.Base, c.Last)
		}
		for i, r := range c.Regs {
			if r.Addr != c.Base+uint16(i) || r.Name == "" || r.Desc == "" || len(r.Fields) == 0 {
				t.Errorf("%s register %d: %+v", c.Name, i, r)
			}
			if names[r.Name] {
				t.Errorf("register name %s twice", r.Name)
			}
			names[r.Name] = true
			used := byte(0)
			for _, f := range r.Fields {
				if f.Mask()&used != 0 {
					t.Errorf("%s: field %s overlaps", r.Name, f.Name)
				}
				used |= f.Mask()
				if f.Values != nil && len(f.Values) != 1<<f.Width {
					t.Errorf("%s: field %s has %d values", r.Name, f.Name, len(f.Values))
				}
				for v := 0; v < 1<<f.Width; v++ {
					if f.Format(uint8(v)) == "" {
						t.Errorf("%s.%s: no text for %d", r.Name, f.Name, v)
					}
				}
			}
		}
	}
	if c, r := Find(0x9005); c != VIC || r.Name != "VICCR5" {
		t.Fatal("Find $9005")
	}
	if c, _ := Find(0x9130); c != nil {
		t.Fatal("$9130 is a register")
	}
	// The power-on value of $900F ($1B): border cyan, normal mode, white
	// background.
	vf := VIC.Register(0x900F).Decode(0x1B)
	if vf[0].Text != "3 cyan" || vf[1].Text != "normal" || vf[2].Text != "1 white" {
		t.Fatalf("$900F = %+v", vf)
	}
}

// The screen and character memory follow $9002 and $9005 as the KERNAL
// sets them (values read from xvic after a reset).
func TestVideoAddresses(t *testing.T) {
	for _, c := range []struct {
		r9002, r9005         byte
		screen, chars, color uint16
	}{
		{0x96, 0xF0, 0x1E00, 0x8000, 0x9600}, // unexpanded and +3K
		{0x16, 0xC0, 0x1000, 0x8000, 0x9400}, // +8K and more
		{0x16, 0xCF, 0x1000, 0x1C00, 0x9400},
		{0x16, 0xC2, 0x1000, 0x8800, 0x9400},
	} {
		if s := ScreenAddr(c.r9002, c.r9005); s != c.screen {
			t.Errorf("screen of %02X/%02X = $%04X", c.r9002, c.r9005, s)
		}
		if a := CharsetAddr(c.r9005); a != c.chars {
			t.Errorf("chars of %02X = $%04X", c.r9005, a)
		}
		if a := ColorAddr(c.r9002); a != c.color {
			t.Errorf("colour of %02X = $%04X", c.r9002, a)
		}
	}
}

func TestLayouts(t *testing.T) {
	for _, e := range Expansions() {
		l, ok := LayoutOf(e)
		if !ok || l.Expansion != e || l.ViceMemory == "" {
			t.Fatalf("%s: %+v", e, l)
		}
		// BASIC lives in RAM, the screen too.
		for a := uint32(l.BasicStart); a < uint32(l.BasicEnd); a += 0x80 {
			if !l.HasRAM(a) {
				t.Errorf("%s: BASIC at $%04X is not RAM", e, a)
			}
		}
		if !l.HasRAM(uint32(l.Screen)) || !l.HasRAM(uint32(l.Screen)+ScreenSize-1) {
			t.Errorf("%s: screen not in RAM", e)
		}
		for _, r := range l.Empty() {
			for a := r.Start; a < r.End; a += 0x100 {
				if l.HasRAM(a) {
					t.Errorf("%s: empty $%04X is RAM", e, a)
				}
			}
		}
	}
	if _, ok := LayoutOf("64k"); ok {
		t.Fatal("64k known")
	}
	l, _ := LayoutOf(Unexpanded)
	if e := l.Empty(); len(e) != 3 || e[1] != (Range{0x2000, 0x8000}) {
		t.Fatalf("unexpanded empty = %v", e)
	}
}
