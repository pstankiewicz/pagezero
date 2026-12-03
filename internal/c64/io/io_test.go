package io

import (
	"math"
	"testing"
)

func TestTablesAreConsistent(t *testing.T) {
	wantLen := map[*Chip]int{Port: 2, VIC: 0x2F, SID: 0x1D, CIA1: 16, CIA2: 16}
	for _, c := range Chips() {
		if len(c.Regs) != wantLen[c] {
			t.Errorf("%s has %d registers, want %d", c.Name, len(c.Regs), wantLen[c])
		}
		for i := range c.Regs {
			r := &c.Regs[i]
			if r.Addr != c.Base+uint16(i) {
				t.Errorf("%s register %d has address $%04X", c.Name, i, r.Addr)
			}
			if r.Name == "" || r.Desc == "" || len(r.Fields) == 0 {
				t.Errorf("%s $%04X is not documented", c.Name, r.Addr)
			}
			var used byte
			for j := range r.Fields {
				f := &r.Fields[j]
				if f.Name == "" || f.Desc == "" || f.Width == 0 || f.Shift+f.Width > 8 {
					t.Errorf("%s: bad field %+v", r.Name, f)
				}
				if used&f.Mask() != 0 {
					t.Errorf("%s: field %s overlaps another", r.Name, f.Name)
				}
				used |= f.Mask()
				if f.Values != nil && len(f.Values) != 1<<f.Width {
					t.Errorf("%s.%s: %d values for %d bits", r.Name, f.Name, len(f.Values), f.Width)
				}
				for x := 0; x < 1<<f.Width; x++ {
					if f.Format(uint8(x)) == "" {
						t.Errorf("%s.%s: empty text for %d", r.Name, f.Name, x)
					}
				}
			}
		}
	}
}

func TestFind(t *testing.T) {
	for _, tc := range []struct {
		addr uint16
		chip *Chip
		reg  string
	}{
		{0x0000, Port, "D6510"}, {0x0001, Port, "R6510"}, {0x0002, nil, ""},
		{0xD020, VIC, "EXTCOL"}, {0xD040, VIC, "SP0X"}, {0xD060, VIC, "EXTCOL"},
		{0xD02F, VIC, ""}, {0xD3FF, VIC, ""},
		{0xD418, SID, "SIGVOL"}, {0xD438, SID, "SIGVOL"}, {0xD41D, SID, ""},
		{0xDC00, CIA1, "CIAPRA"}, {0xDC1D, CIA1, "CIAICR"}, {0xDD00, CIA2, "CI2PRA"},
		{0xDDFE, CIA2, "CIACRA"}, {0xDE00, nil, ""}, {0xD800, nil, ""},
	} {
		c, r := Find(tc.addr)
		if c != tc.chip {
			t.Errorf("$%04X: chip %v", tc.addr, c)
			continue
		}
		name := ""
		if r != nil {
			name = r.Name
		}
		if name != tc.reg {
			t.Errorf("$%04X: register %q, want %q", tc.addr, name, tc.reg)
		}
	}
}

func fields(t *testing.T, addr uint16, v byte) map[string]string {
	t.Helper()
	_, r := Find(addr)
	if r == nil {
		t.Fatalf("no register at $%04X", addr)
	}
	out := map[string]string{}
	for _, f := range r.Decode(v) {
		out[f.Field.Name] = f.Text
	}
	return out
}

func TestVICDecode(t *testing.T) {
	f := fields(t, 0xD011, 0x1B)
	if f["YSCROLL"] != "3" || f["RSEL"] != "25 rows" || f["DEN"] != "on" || f["BMM"] != "text" || f["ECM"] != "off" || f["RST8"] != "off" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xD011, 0xBB)
	if f["BMM"] != "bitmap" || f["RST8"] != "on" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xD016, 0xC8)
	if f["XSCROLL"] != "0" || f["CSEL"] != "40 columns" || f["MCM"] != "off" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xD018, 0x15)
	if f["CB"] != "+$1000" || f["VM"] != "+$0400" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xD020, 0x0E)
	if f["COLOR"] != "14 light blue" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xD015, 0b101)
	if f["SPR0"] != "on" || f["SPR1"] != "off" || f["SPR2"] != "on" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xD019, 0x81)
	if f["IRST"] != "on" || f["IRQ"] != "on" || f["ILP"] != "off" {
		t.Fatalf("%v", f)
	}
}

func TestSIDWriteOnlyReadsAsUnknown(t *testing.T) {
	_, r := Find(0xD404)
	if r.Access != WriteOnly {
		t.Fatal("voice control is write-only")
	}
	for _, f := range r.Decode(0xFF) {
		if f.Known || f.Text != "unknown" {
			t.Fatalf("%+v", f)
		}
	}
	for _, f := range r.DecodeKnown(0x41) {
		if !f.Known {
			t.Fatal("DecodeKnown must decode")
		}
	}
	// The read-only registers decode normally.
	_, r = Find(0xD41B)
	if r.Access != ReadOnly || !r.Decode(7)[0].Known {
		t.Fatal("OSC3 is readable")
	}
	for _, c := range []uint16{0xD400, 0xD415, 0xD418} {
		if _, r := Find(c); r.Access != WriteOnly {
			t.Fatalf("$%04X should be write-only", c)
		}
	}
	for _, c := range []uint16{0xD419, 0xD41A, 0xD41B, 0xD41C} {
		if _, r := Find(c); r.Access != ReadOnly {
			t.Fatalf("$%04X should be read-only", c)
		}
	}
}

func TestSIDVoicesAndFilter(t *testing.T) {
	regs := make([]byte, 0x1D)
	regs[7+0], regs[7+1] = 0x34, 0x12 // voice 2 frequency $1234
	regs[7+2], regs[7+3] = 0x00, 0x08 // pulse width $800
	regs[7+4] = 0x41                  // pulse + gate
	regs[7+5], regs[7+6] = 0x2A, 0xF4 // A=2 D=10, S=15 R=4
	v := DecodeVoice(regs, 1)
	if v.Freq != 0x1234 || v.PulseWidth != 0x800 || !v.Gate || v.Sync || v.Waveform != "pulse" ||
		v.Attack != 2 || v.Decay != 10 || v.Sustain != 15 || v.Release != 4 {
		t.Fatalf("%+v", v)
	}
	if v.PulseDuty() != 50 || v.AttackMS() != 16 || v.DecayMS() != 1500 || v.ReleaseMS() != 114 {
		t.Fatalf("%v %d %d %d", v.PulseDuty(), v.AttackMS(), v.DecayMS(), v.ReleaseMS())
	}
	if hz := v.Hz(ClockPAL); math.Abs(hz-0x1234*985248.0/16777216) > 1e-9 {
		t.Fatalf("hz %v", hz)
	}
	if Waveform(0x80) != "noise" || Waveform(0x30) != "triangle+sawtooth" || Waveform(0) != "none" {
		t.Fatal("waveform names")
	}
	regs[0x15], regs[0x16], regs[0x17], regs[0x18] = 0x05, 0x80, 0xF5, 0x1F
	fl := DecodeFilter(regs)
	if fl.Cutoff != 5|0x80<<3 || fl.Resonance != 15 || !fl.Voice[0] || fl.Voice[1] || !fl.Voice[2] ||
		!fl.LowPass || fl.BandPass || fl.Volume != 15 || fl.Voice3Off {
		t.Fatalf("%+v", fl)
	}
	_ = DecodeVoice(nil, 7) // short input is fine
	_ = DecodeFilter(nil)
}

func TestCIADecode(t *testing.T) {
	f := fields(t, 0xDD00, 0x97)
	if f["VA"] != "bank 0 $0000-$3FFF" {
		t.Fatalf("%v", f)
	}
	if f := fields(t, 0xDD00, 0x94); f["VA"] != "bank 3 $C000-$FFFF" {
		t.Fatalf("%v", f)
	}
	if b, base := VICBank(0x95); b != 2 || base != 0x8000 {
		t.Fatal(b, base)
	}
	f = fields(t, 0xDC00, 0x7E) // up pressed
	if f["JOY UP"] != "pressed" || f["JOY DOWN"] != "released" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xDC0D, 0x81)
	if f["TA"] != "on" || f["IR"] != "on" || f["TB"] != "off" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xDC0E, 0x01)
	if f["START"] != "on" || f["RUNMODE"] != "continuous" || f["INMODE"] != "system clock (phi2)" || f["TODIN"] != "60 Hz" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xDC0F, 0x29)
	if f["RUNMODE"] != "one-shot" || f["INMODE"] != "CNT pin" {
		t.Fatalf("%v", f)
	}
	f = fields(t, 0xDC03, 0xF0)
	if f["PB4"] != "output" || f["PB0"] != "input" {
		t.Fatalf("%v", f)
	}
}

func TestCIATimersAndTOD(t *testing.T) {
	regs := make([]byte, 16)
	regs[4], regs[5] = 0x10, 0x27
	regs[6], regs[7] = 0x01, 0x00
	regs[14], regs[15] = 0x01, 0x29
	a, b := DecodeTimers(regs)
	if a.Value != 10000 || !a.Running || a.OneShot || a.Input != "system clock (phi2)" {
		t.Fatalf("%+v", a)
	}
	if b.Value != 1 || !b.Running || !b.OneShot || b.Input != "CNT pin" {
		t.Fatalf("%+v", b)
	}
	regs[8], regs[9], regs[10], regs[11] = 5, 0x59, 0x30, 0x91 // 11:30:59.5 PM
	tod := DecodeTOD(regs)
	if tod != (TOD{Hours: 11, Minutes: 30, Seconds: 59, Tenths: 5, PM: true}) || tod.String() != "11:30:59.5 PM" {
		t.Fatalf("%+v %s", tod, tod)
	}
	_, _ = DecodeTimers(nil)
	_ = DecodeTOD(nil)
}

func TestProcessorPort(t *testing.T) {
	cases := []struct {
		port       byte
		a, d, e    Mapping
		addr       uint16
		visibleAt  Mapping
		desc       string
		wantLORAM  bool
		wantCHAREN bool
	}{
		{0x37, BASICROM, IOArea, KERNALROM, 0xA000, BASICROM, "default", true, true},
		{0x36, RAM, IOArea, KERNALROM, 0xA000, RAM, "no BASIC", false, true},
		{0x35, RAM, IOArea, RAM, 0xE000, RAM, "I/O only", true, true},
		{0x34, RAM, RAM, RAM, 0xD000, RAM, "all RAM", false, true},
		{0x33, BASICROM, CharROM, KERNALROM, 0xD000, CharROM, "char ROM", true, false},
		{0x32, RAM, CharROM, KERNALROM, 0xFFFF, KERNALROM, "char ROM, no BASIC", false, false},
		{0x31, RAM, CharROM, RAM, 0xD123, CharROM, "char ROM, no KERNAL", true, false},
		{0x30, RAM, RAM, RAM, 0xD000, RAM, "all RAM", false, false},
	}
	for _, tc := range cases {
		c := Config(tc.port)
		if c.A000 != tc.a || c.D000 != tc.d || c.E000 != tc.e || c.Visible(tc.addr) != tc.visibleAt ||
			c.LORAM != tc.wantLORAM || c.CHAREN != tc.wantCHAREN {
			t.Errorf("$%02X (%s): %+v", tc.port, tc.desc, c)
		}
	}
	if Config(0x37).Visible(0x0801) != RAM || Config(0x37).Visible(0xC000) != RAM {
		t.Fatal("$0801 and $C000 are RAM")
	}
	if EffectivePort(0x00, 0x00)&7 != 7 || EffectivePort(0x07, 0x00)&7 != 0 || EffectivePort(0x05, 0x02)&7 != 0b010 {
		t.Fatal("EffectivePort")
	}
	_, r := Find(1)
	f := map[string]string{}
	for _, x := range r.Decode(0x37) {
		f[x.Field.Name] = x.Text
	}
	if f["LORAM"] != "BASIC ROM" || f["CHAREN"] != "I/O" || f["HIRAM"] != "KERNAL ROM" {
		t.Fatalf("%v", f)
	}
}

func TestDecodeBlock(t *testing.T) {
	views := VIC.Decode([]byte{1, 2})
	if len(views) != 0x2F || views[0].Value != 1 || views[1].Value != 2 || views[2].Value != 0 {
		t.Fatalf("%v", views[:3])
	}
	if len(SID.Decode(nil)) != 0x1D {
		t.Fatal("SID block")
	}
}

func TestFieldBits(t *testing.T) {
	f := Field{Shift: 4, Width: 3}
	if f.Bits() != "6-4" || (&Field{Shift: 2, Width: 1}).Bits() != "2" || f.Mask() != 0x70 || f.Extract(0x5A) != 5 {
		t.Fatal("bits")
	}
}
