package sid

import "testing"

// TestVsidCIA2PortA reads $DD00 in vsid and in the engine with the data
// direction register and the data register at several values: bits 0-5 are
// the CIA's pins, bits 6 and 7 the clock and data lines of the serial bus.
// vsid has no drive on the bus, as the engine. (x64sc has drive 8, whose
// firmware answers on the bus, so its bits 6 and 7 are not a reference.)
func TestVsidCIA2PortA(t *testing.T) {
	var code []byte
	reg := uint16(0)
	for _, ddr := range []byte{0x00, 0x3F, 0xFF, 0x30, 0x10, 0x20, 0x08, 0xC0} {
		code = cat(code, lda(ddr), sta(0xDD02))
		for _, pra := range []byte{0x00, 0xFF, 0x10, 0x20, 0x30, 0x08, 0xC7, 0x97} {
			code = cat(code, lda(pra), sta(0xDD00), ldaAbs(0xDD00), sta(0xD400+reg%0x18))
			reg++
		}
	}
	code = cat(code, lda(0x3F), sta(0xDD02), lda(0x97), sta(0xDD00), rts())
	f := sidFile{load: 0x1000, init: 0x1000, play: uint16(0x1000 + len(code)), data: cat(code, rts())}
	raw := f.bytes()
	got := vsidWrites(t, raw, 100000)
	_, eng, err := engineTraceErr(t, raw, 1, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	pick := func(w []traceWrite) []traceWrite {
		var out []traceWrite
		for _, x := range w {
			if x.reg != 0x18 { // $D418: the volume of vsid's driver
				out = append(out, x)
			}
		}
		return out
	}
	g, e := pick(got), pick(eng)
	if len(g) < int(reg) || len(e) < int(reg) {
		t.Fatalf("stores: vsid %d, engine %d, want %d", len(g), len(e), reg)
	}
	for i := 0; i < int(reg); i++ {
		if g[i].val != e[i].val {
			t.Errorf("read %d (DDR, PRA %d of 8): vsid $%02X, engine $%02X", i, i%8, g[i].val, e[i].val)
		}
	}
}
