package sid

import "testing"

func TestParseFlagsMUSPlaySIDBASIC(t *testing.T) {
	f := okFile()
	f.flags = 2
	tune, err := Parse(f.bytes())
	if err != nil || !tune.PlaySID || tune.MUS || tune.BASIC {
		t.Errorf("PSID flag 2: %+v %v", tune, err)
	}
	f.flags = 1
	f.data = []byte{0, 0x09, 2, 0, 2, 0, 2, 0, 1, 0x4F, 1, 0x4F, 1, 0x4F}[2:]
	if tune, err = Parse(f.bytes()); err != nil || !tune.MUS || tune.PlaySID {
		t.Errorf("PSID flag 1: %+v %v", tune, err)
	}
	r := okFile()
	r.magic, r.load, r.init, r.play, r.flags = "RSID", 0x0801, 0, 0, 2
	if tune, err = Parse(r.bytes()); err != nil || !tune.BASIC || tune.PlaySID {
		t.Errorf("RSID flag 2: %+v %v", tune, err)
	}
	r.flags = 0
	if tune, err = Parse(r.bytes()); err != nil || tune.BASIC {
		t.Errorf("RSID flag 0: %+v %v", tune, err)
	}
}

// writeUnderIO is init code that switches the I/O area out ($01 = $34), writes
// the SID and switches it back.
func writeUnderIO() []byte {
	return cat(
		lda(0x34), staZP(0x01),
		lda(0x0F), sta(0xD418),
		lda(0x45), sta(0xD400),
		lda(0x37), staZP(0x01),
		rts(),
	)
}

func TestPlaySIDSpecialIOReachesTheChip(t *testing.T) {
	cases := []struct {
		name string
		f    sidFile
		want bool
	}{
		{"plain PSID: RAM only", sidFile{load: 0x1000, init: 0x1000, data: writeUnderIO()}, false},
		{"PlaySID flag", sidFile{load: 0x1000, init: 0x1000, flags: 2, data: writeUnderIO()}, true},
		{"init in $D000-$DFFF", sidFile{load: 0xD000, init: 0xD000, data: cat(lda(0x0F), sta(0xD418), lda(0x45), sta(0xD400), rts())}, true},
		{"play in $D000-$DFFF", sidFile{load: 0xD000, init: 0xD000, play: 0xD003, data: cat(rts(), nop(), nop(), lda(0x45), sta(0xD400), rts())}, true},
		{"RSID with the flag is not PlaySID", sidFile{magic: "RSID", load: 0x1000, init: 0x1000, data: writeUnderIO()}, false},
	}
	for _, c := range cases {
		e, chips := newTestEngine(t, c.f, Config{})
		if err := e.Start(1); err != nil {
			t.Fatal(err)
		}
		runFrames(t, e, 2)
		got := len((*chips)[0].writesTo(0)) > 0
		if got != c.want {
			t.Errorf("%s: SID write seen = %v, want %v", c.name, got, c.want)
		}
		// The byte goes to the RAM under the I/O area as well.
		if c.want && e.m.ram[0xD400] != 0x45 {
			t.Errorf("%s: the RAM under the SID was not written", c.name)
		}
	}
}

// With I/O on nothing changes: one write, one chip write.
func TestPlaySIDModeDoesNotDoubleWrites(t *testing.T) {
	f := sidFile{load: 0x1000, init: 0x1000, flags: 2, data: cat(lda(0x45), sta(0xD400), rts())}
	e, chips := newTestEngine(t, f, Config{})
	e.Start(1)
	runFrames(t, e, 1)
	if n := len((*chips)[0].writesTo(0)); n != 1 {
		t.Errorf("%d chip writes for one store", n)
	}
}

// Reads under the I/O area stay RAM: a tune can keep data there.
func TestPlaySIDModeReadsStayRAM(t *testing.T) {
	code := cat(
		lda(0x34), staZP(0x01),
		lda(0x77), sta(0xD41B),
		ldaAbs(0xD41B), staZP(0x02),
		lda(0x37), staZP(0x01),
		rts(),
	)
	e, _ := newTestEngine(t, sidFile{load: 0x1000, init: 0x1000, flags: 2, data: code}, Config{})
	e.Start(1)
	runFrames(t, e, 1)
	if e.m.ram[0x02] != 0x77 {
		t.Errorf("read back $%02X, want $77 from the RAM", e.m.ram[0x02])
	}
}
