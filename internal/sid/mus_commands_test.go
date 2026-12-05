package sid

import "testing"

func musRun(t *testing.T, v1 musStream, frames int) (*Engine, *fakeChip) {
	t.Helper()
	e, chips := musEngine(t, mus(v1, nil, nil, ""), nil, Config{})
	runFrames(t, e, frames)
	return e, (*chips)[0]
}

func distinctValues(c *fakeChip, reg uint8) map[byte]bool {
	seen := map[byte]bool{}
	for _, w := range c.writesTo(reg) {
		seen[w.Val] = true
	}
	return seen
}

func TestMUSVoice3OffAndVolumeBump(t *testing.T) {
	_, c := musRun(t, musStream{}.voice3Off(true).note(durQuarter, 0, 1, 4, 0), 3)
	if w := c.writesTo(0x18); w[len(w)-1].Val&0x80 == 0 {
		t.Errorf("voice 3 off: $D418 = $%02X", w[len(w)-1].Val)
	}
	_, c = musRun(t, musStream{}.voice3Off(true).voice3Off(false).note(durQuarter, 0, 1, 4, 0), 3)
	if w := c.writesTo(0x18); w[len(w)-1].Val&0x80 != 0 {
		t.Errorf("voice 3 back on: $D418 = $%02X", w[len(w)-1].Val)
	}
	// BMP: c=1 volume down, c=0 up; the high nibble 2 of 3-O is not a bump.
	_, c = musRun(t, musStream{}.vol(8).bmp(true).bmp(true).bmp(false).note(durQuarter, 0, 1, 4, 0), 3)
	if w := c.writesTo(0x18); w[len(w)-1].Val&0x0F != 7 {
		t.Errorf("volume after 8, -1, -1, +1: %d, want 7", w[len(w)-1].Val&0x0F)
	}
}

func TestMUSPortamentoAndVibratoSwitch(t *testing.T) {
	vib := func(off bool) int {
		_, c := musRun(t, musStream{}.tempo(0x80).cmd(0x76, 100).cmd(0x86, 20).pvOff(off).note(durWhole, 0, 1, 4, 0), 60)
		return len(distinctValues(c, 0))
	}
	if on, off := vib(false), vib(true); on < 4 || off != 1 {
		t.Errorf("distinct frequencies with vibrato on %d and off %d", on, off)
	}
}

func TestMUSJiffyClock(t *testing.T) {
	// $4000 is a period of 16385 cycles, $2000 of 8193.
	for _, tc := range []struct{ timer, period int }{{0x4000, 0x4001}, {0x2000, 0x2001}, {0x40C0, 0x40C1}} {
		v := musStream{}.tempo(0x10).jif(tc.timer).note(durQuarter, 0, 1, 4, 0).note(durQuarter, 0, 1, 4, 0)
		e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
		runFrames(t, e, 40)
		var on []uint64
		for _, w := range (*chips)[0].writesTo(0x04) {
			if w.Val&1 != 0 {
				on = append(on, w.Cycle)
			}
		}
		if len(on) != 2 {
			t.Fatalf("timer %X: %d notes", tc.timer, len(on))
		}
		if d := int64(on[1] - on[0]); d < int64(4*tc.period)-60 || d > int64(4*tc.period)+60 {
			t.Errorf("timer %X: four jiffies took %d cycles, want %d", tc.timer, d, 4*tc.period)
		}
	}
}

func TestMUSStatusCommands(t *testing.T) {
	v := musStream{}.utl(10).utv(20).flg(0x5A).aux(0x33).ms(321).tempo(0x80).note(durHalf, 0, 1, 4, 0)
	e, _ := musRun(t, v, 5) // five jiffies
	s, ok := e.MUSStatus(0)
	if !ok {
		t.Fatal("no status")
	}
	if s.Flag != 0x5A || s.Aux != 0x33 || s.Measure[0] != 321 {
		t.Errorf("status %+v", s)
	}
	if s.Utility != 10-4 || s.UtilityVoice[0] != 20-4 || s.UtilityVoice[1] != 0 {
		t.Errorf("utility jiffies %d and %v after five jiffies, want 6 and 16", s.Utility, s.UtilityVoice)
	}
	if _, ok := e.MUSStatus(1); ok {
		t.Error("status of a chip that has no player")
	}
	e2, _ := newTestEngine(t, counterTune(), Config{})
	if _, ok := e2.MUSStatus(0); ok {
		t.Error("status of a tune that is not MUS")
	}
}

// Auto filter: the cutoff follows the note.
func TestMUSAutoFilter(t *testing.T) {
	v := musStream{}.tempo(0x10).aut(10).note(durQuarter, 0, 1, 4, 0).note(durQuarter, 0, 6, 4, 0)
	_, c := musRun(t, v, 20)
	got := c.writesTo(0x16)
	var cut []byte
	for _, w := range got {
		cut = append(cut, w.Val)
	}
	// C4 is note 60: 2*60+10; A4 is 69: 2*69+10.
	if len(cut) < 2 || cut[0] != 130 || cut[len(cut)-1] != 148 {
		t.Errorf("cutoff writes %v, want 130 then 148", cut)
	}
}

func TestMUSModulation(t *testing.T) {
	base := func(dst byte, scale int8, src byte) musStream {
		return musStream{}.tempo(0x80).lfo(false).rup(8).src(src).dst(dst).sca(scale).max(255).note(durWhole, 0, 1, 4, 0)
	}
	// LFO to the frequency, to the pulse width and to the cutoff.
	_, c := musRun(t, base(1, 7, 0), 60)
	if n := len(distinctValues(c, 0)); n < 6 {
		t.Errorf("LFO on the frequency: %d distinct low bytes", n)
	}
	_, c = musRun(t, base(2, 7, 0), 60)
	if n := len(distinctValues(c, 2)); n < 6 {
		t.Errorf("LFO on the pulse width: %d distinct values", n)
	}
	_, c = musRun(t, base(3, 7, 0), 60)
	if n := len(distinctValues(c, 0x16)); n < 4 {
		t.Errorf("LFO on the cutoff: %d distinct values", n)
	}
	// No scale, no destination or no source change: still.
	_, c = musRun(t, base(1, 0, 0), 60)
	if n := len(distinctValues(c, 0)); n != 1 {
		t.Errorf("scale 0: %d distinct low bytes", n)
	}
	_, c = musRun(t, base(0, 7, 0), 60)
	if n := len(distinctValues(c, 0)); n != 1 {
		t.Errorf("destination off: %d distinct low bytes", n)
	}
	// MAX 0 kills the modulation.
	_, c = musRun(t, musStream{}.tempo(0x80).lfo(false).rup(8).src(0).dst(1).sca(7).max(0).note(durWhole, 0, 1, 4, 0), 60)
	if n := len(distinctValues(c, 0)); n != 1 {
		t.Errorf("max 0: %d distinct low bytes", n)
	}
	// A pulse LFO has two levels.
	_, c = musRun(t, musStream{}.tempo(0x80).lfo(true).rup(4).src(0).dst(1).sca(5).note(durWhole, 0, 1, 4, 0), 60)
	if n := len(distinctValues(c, 0)); n != 2 {
		t.Errorf("pulse LFO: %d distinct low bytes, want 2", n)
	}
	// RUP and RDN set the direction of the LFO.
	e, _ := musRun(t, musStream{}.rup(5).note(durQuarter, 0, 1, 4, 0), 2)
	if e.mus[0].v[0].lfoRate != 5 {
		t.Errorf("rate after RUP 5: %d", e.mus[0].v[0].lfoRate)
	}
	e, _ = musRun(t, musStream{}.rdn(5).note(durQuarter, 0, 1, 4, 0), 2)
	if e.mus[0].v[0].lfoRate != -5 {
		t.Errorf("rate after RDN 5: %d", e.mus[0].v[0].lfoRate)
	}
}

// OSC3 and ENV3 as the source: read from the chip.
func TestMUSModulationFromOSC3AndENV3(t *testing.T) {
	for _, src := range []byte{1, 2} {
		freq := func(level byte) int {
			v := musStream{}.tempo(0x80).src(src).dst(1).sca(7).note(durWhole, 0, 1, 4, 0)
			tune, err := ParseMUS(mus(v, nil, nil, ""), nil)
			if err != nil {
				t.Fatal(err)
			}
			factory, chips := fakeFactory()
			e, err := NewEngine(tune, Config{NewChip: factory})
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			e.Start(1)
			(*chips)[0].osc, (*chips)[0].en = level, level
			runFrames(t, e, 3)
			c := (*chips)[0]
			var f int
			for _, w := range c.writes {
				switch w.Reg {
				case 0:
					f = f&0xFF00 | int(w.Val)
				case 1:
					f = f&0xFF | int(w.Val)<<8
				}
			}
			return f
		}
		if lo, hi := freq(0), freq(255); lo >= hi {
			t.Errorf("source %d: frequency %d at level 0 and %d at 255", src, lo, hi)
		}
	}
}

func TestMUSEveryCommandByteIsHandled(t *testing.T) {
	// All 65536 command/option pairs run without a panic or a hang.
	for c := 0; c < 256; c++ {
		var v musStream
		for o := 0; o < 256; o++ {
			if c&3 == 0 {
				continue // notes
			}
			v = v.cmd(byte(c), byte(o))
		}
		if len(v) == 0 {
			continue
		}
		v = v.note(durEighth, 0, 1, 4, 0)
		e, _ := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
		runFrames(t, e, 3)
	}
}
