package sidregs

import (
	"strings"
	"testing"
)

func TestDecodeVoiceAndFilter(t *testing.T) {
	var r [32]byte
	r[0], r[1] = 0x34, 0x12 // freq $1234
	r[2], r[3] = 0xCD, 0xFB // pulse width $0BCD (the top nibble is unused)
	r[4] = CtlGate | CtlPulse | CtlRing
	r[5], r[6] = 0x2A, 0xF4
	r[7+4] = CtlTri | CtlSaw | CtlSync
	r[14+4] = CtlNoise | CtlTest
	r[21], r[22] = 0x05, 0x80 // cutoff: 0x80<<3 | 5
	r[23] = 0xAD              // resonance 10, voices 1 and 3, external input
	r[24] = ModeLP | ModeHP | Mode3Off | 0x0C
	c := Decode(r, 0x77, 0x66)
	v := c.Voices[0]
	if v.Freq != 0x1234 || v.PW != 0x0BCD || !v.Gate || !v.Pulse || !v.Ring || v.Sync || v.Tri {
		t.Errorf("voice 1: %+v", v)
	}
	if v.Attack != 2 || v.Decay != 10 || v.Sustain != 15 || v.Release != 4 {
		t.Errorf("adsr: %+v", v)
	}
	if v.WaveName() != "--P-" || c.Voices[1].WaveName() != "TS--" || c.Voices[2].WaveName() != "---N" {
		t.Errorf("wave names %q %q %q", v.WaveName(), c.Voices[1].WaveName(), c.Voices[2].WaveName())
	}
	if (Voice{}).WaveName() != "----" {
		t.Error("no wave")
	}
	if !c.Voices[1].Sync || !c.Voices[2].Test {
		t.Error("sync or test")
	}
	if c.Cutoff != 0x405 || c.Resonance != 10 {
		t.Errorf("filter: cutoff %#x res %d", c.Cutoff, c.Resonance)
	}
	if !c.Voices[0].FilterRouted || c.Voices[1].FilterRouted || !c.Voices[2].FilterRouted || !c.ExtRouted {
		t.Errorf("routing %+v", c)
	}
	if !c.LP || c.BP || !c.HP || !c.Off3 || c.Volume != 12 || c.Osc3 != 0x77 || c.Env3 != 0x66 {
		t.Errorf("mode %+v", c)
	}
}

func TestNoteNames(t *testing.T) {
	cases := []struct {
		midi  int
		clock float64
		name  string
	}{
		{69, ClockPAL, "A-4"}, {60, ClockPAL, "C-4"}, {61, ClockNTSC, "C#4"}, {12, ClockPAL, "C-0"},
		{106, ClockPAL, "A#7"}, {45, ClockNTSC, "A-2"},
	}
	for _, c := range cases {
		f := FreqFor(c.midi, c.clock)
		name, cents, hz := NoteName(f, c.clock)
		if name != c.name || cents < -3 || cents > 3 || hz <= 0 {
			t.Errorf("midi %d clock %v: freq %#x -> %q %+d cents %.2f Hz", c.midi, c.clock, f, name, cents, hz)
		}
		if MIDIName(c.midi) != c.name {
			t.Errorf("MIDIName(%d) = %q", c.midi, MIDIName(c.midi))
		}
	}
	// Known table values: C-0 is $0116 on PAL (C64 Programmer's Reference
	// Guide, appendix E), A-4 is $1D45 at the PAL clock.
	if f := FreqFor(12, ClockPAL); f != 0x0116 {
		t.Errorf("C-0 PAL = %#x", f)
	}
	if f := FreqFor(69, ClockPAL); f != 0x1D45 {
		t.Errorf("A-4 PAL = %#x", f)
	}
	if n, _, _ := NoteName(0, ClockPAL); n != "" {
		t.Errorf("freq 0 is %q", n)
	}
	if n, _, _ := NoteName(1, ClockPAL); n != "" {
		t.Errorf("freq 1 is %q", n)
	}
	// Sharp and flat of a note show as cents.
	f := FreqFor(69, ClockPAL) + FreqFor(69, ClockPAL)/60
	if _, cents, _ := NoteName(f, ClockPAL); cents < 20 || cents > 35 {
		t.Errorf("cents %d", cents)
	}
}

func TestTablesAreMonotonicAndDifferByClock(t *testing.T) {
	pal, ntsc := Table(ClockPAL), Table(ClockNTSC)
	for i := 1; i < len(pal); i++ {
		if pal[i] <= pal[i-1] || ntsc[i] <= ntsc[i-1] {
			t.Fatalf("not increasing at %d", i)
		}
	}
	if pal[0] == ntsc[0] && pal[60] == ntsc[60] {
		t.Error("PAL and NTSC tables are equal")
	}
	if pal[94] == 65535 || ntsc[94] == 65535 {
		t.Error("top note clipped")
	}
	if FreqFor(200, ClockPAL) != 65535 || FreqFor(-200, ClockPAL) != 0 {
		t.Error("clamping")
	}
}

func TestEnvelopeTimes(t *testing.T) {
	if AttackMs(0) != 2 || AttackMs(15) != 8000 || DecayMs(0) != 6 || DecayMs(15) != 24000 || AttackMs(255) != 8000 {
		t.Error("envelope tables")
	}
}

func TestPianoLayout(t *testing.T) {
	cases := map[string]int{"Z": 0, "S": 1, "M": 11, ",": 12, "/": 16, "Q": 12, "2": 13, "U": 23, "P": 28, "5": 18, "7": 22}
	for k, want := range cases {
		if got, ok := KeySemitone(k); !ok || got != want {
			t.Errorf("%s: %d %v, want %d", k, got, ok, want)
		}
	}
	if _, ok := KeySemitone("A"); ok {
		t.Error("A is not a piano key")
	}
	if n, ok := MIDIOf("z", DefaultOctave); !ok || n != 48 {
		t.Errorf("z in octave 3 = %d", n)
	}
	if n, _ := MIDIOf("Q", 3); n != 60 {
		t.Errorf("Q = %d", n)
	}
	if _, ok := MIDIOf("P", MaxOctave); ok {
		t.Error("a note above the chip's range")
	}
	if _, ok := MIDIOf("Z", MinOctave-1); ok {
		t.Error("below C-0")
	}
	seen := map[string]bool{}
	for _, k := range PianoKeys() {
		if seen[k] {
			t.Errorf("key %s twice", k)
		}
		seen[k] = true
	}
}

func TestHex(t *testing.T) {
	var r [32]byte
	r[0], r[24] = 0xAB, 0x0F
	rows := Hex(r, 0xD400)
	if len(rows) != 4 || !strings.HasPrefix(rows[0], "D400: AB 00") || rows[3] != "D418: 0F" {
		t.Errorf("%q", rows)
	}
}
