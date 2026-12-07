// Package sidregs decodes the registers of a SID chip ($D400-$D418 and the
// readable OSC3 and ENV3) into fields a user can read, turns frequency
// register values into note names and back, and holds the note tables and the
// computer-keyboard piano layout of the SID keyboard. It is pure Go and
// depends on no other package, so everything here is tested without a window
// or a chip.
package sidregs

import (
	"fmt"
	"math"
)

// Clocks of the machine in Hz.
const (
	ClockPAL  = 985248.0
	ClockNTSC = 1022727.0
)

// The registers of a chip.
const (
	RegFreqLo  = 0 // voice n is at 7*n + offset
	RegFreqHi  = 1
	RegPWLo    = 2
	RegPWHi    = 3
	RegControl = 4
	RegAD      = 5
	RegSR      = 6
	RegFCLo    = 21
	RegFCHi    = 22
	RegResFilt = 23
	RegModeVol = 24
	// Written is the number of registers that can be written ($D400-$D418).
	Written = 25
)

// Control register bits.
const (
	CtlGate  = 1 << 0
	CtlSync  = 1 << 1
	CtlRing  = 1 << 2
	CtlTest  = 1 << 3
	CtlTri   = 1 << 4
	CtlSaw   = 1 << 5
	CtlPulse = 1 << 6
	CtlNoise = 1 << 7
)

// Mode and volume register bits.
const (
	ModeLP   = 1 << 4
	ModeBP   = 1 << 5
	ModeHP   = 1 << 6
	Mode3Off = 1 << 7
)

// Voice is the decoded registers of one voice.
type Voice struct {
	Freq    uint16 // 16 bits
	PW      uint16 // 12 bits
	Control byte
	Attack  byte // 0..15
	Decay   byte
	Sustain byte
	Release byte

	Gate, Sync, Ring, Test bool
	Tri, Saw, Pulse, Noise bool
	FilterRouted           bool
}

// Chip is the decoded registers of one chip.
type Chip struct {
	Voices           [3]Voice
	Cutoff           uint16 // 11 bits
	Resonance        byte   // 0..15
	ExtRouted        bool
	LP, BP, HP, Off3 bool
	Volume           byte // 0..15
	Osc3             byte
	Env3             byte
}

// Decode reads the 32 registers a chip was last written with, and the two
// readable outputs of voice 3.
func Decode(regs [32]byte, osc3, env3 byte) Chip {
	var c Chip
	filt := regs[RegResFilt]
	for i := range c.Voices {
		b := 7 * i
		v := &c.Voices[i]
		v.Freq = uint16(regs[b+RegFreqHi])<<8 | uint16(regs[b+RegFreqLo])
		v.PW = uint16(regs[b+RegPWHi]&0x0F)<<8 | uint16(regs[b+RegPWLo])
		v.Control = regs[b+RegControl]
		v.Attack, v.Decay = regs[b+RegAD]>>4, regs[b+RegAD]&15
		v.Sustain, v.Release = regs[b+RegSR]>>4, regs[b+RegSR]&15
		ctl := v.Control
		v.Gate, v.Sync, v.Ring, v.Test = ctl&CtlGate != 0, ctl&CtlSync != 0, ctl&CtlRing != 0, ctl&CtlTest != 0
		v.Tri, v.Saw, v.Pulse, v.Noise = ctl&CtlTri != 0, ctl&CtlSaw != 0, ctl&CtlPulse != 0, ctl&CtlNoise != 0
		v.FilterRouted = filt>>uint(i)&1 != 0
	}
	c.Cutoff = uint16(regs[RegFCHi])<<3 | uint16(regs[RegFCLo]&7)
	c.Resonance = filt >> 4
	c.ExtRouted = filt&8 != 0
	mv := regs[RegModeVol]
	c.LP, c.BP, c.HP, c.Off3 = mv&ModeLP != 0, mv&ModeBP != 0, mv&ModeHP != 0, mv&Mode3Off != 0
	c.Volume = mv & 15
	c.Osc3, c.Env3 = osc3, env3
	return c
}

// WaveName is the waveforms of the voice as letters: "TSPN" with a dot for
// each one that is off, or "----" when none is on; "TEST" while the test bit
// is set.
func (v Voice) WaveName() string {
	b := []byte("----")
	set := false
	for i, on := range [4]bool{v.Tri, v.Saw, v.Pulse, v.Noise} {
		if on {
			b[i] = "TSPN"[i]
			set = true
		}
	}
	if !set {
		return "----"
	}
	return string(b)
}

// Hz is the frequency a frequency register value makes at a clock.
func Hz(freq uint16, clock float64) float64 {
	return float64(freq) * clock / (1 << 24)
}

// noteNames are the twelve names of a scale, with a dash after the natural
// ones so the names are as wide as the sharps, as in a tracker.
var noteNames = [12]string{"C-", "C#", "D-", "D#", "E-", "F-", "F#", "G-", "G#", "A-", "A#", "B-"}

// NoteName names the note nearest to a frequency register value at a clock
// ("A-4" is 440 Hz, "C-4" the middle C), how many cents it is above (positive)
// or below that note, and the frequency in Hz. A frequency of 0 or one below
// C-0 gives an empty name.
func NoteName(freq uint16, clock float64) (name string, cents int, hz float64) {
	hz = Hz(freq, clock)
	if freq == 0 || hz < 8 {
		return "", 0, hz
	}
	midi := 69 + 12*math.Log2(hz/440)
	n := int(math.Round(midi))
	if n < 12 || n > 12*10+11 {
		return "", 0, hz
	}
	cents = int(math.Round((midi - float64(n)) * 100))
	return fmt.Sprintf("%s%d", noteNames[n%12], n/12-1), cents, hz
}

// MIDIName names a MIDI note number (60 is C-4) or returns "".
func MIDIName(n int) string {
	if n < 12 || n > 12*10+11 {
		return ""
	}
	return fmt.Sprintf("%s%d", noteNames[n%12], n/12-1)
}

// FreqFor is the frequency register value of a MIDI note (A-4 = 69 = 440 Hz)
// at a clock, rounded and limited to 16 bits.
func FreqFor(midi int, clock float64) uint16 {
	hz := 440 * math.Pow(2, float64(midi-69)/12)
	f := math.Round(hz * (1 << 24) / clock)
	switch {
	case f < 0:
		return 0
	case f > 65535:
		return 65535
	}
	return uint16(f)
}

// MaxMIDI is the highest MIDI note the chip can make at either clock: a
// frequency register of 65535 is about 3.8 kHz (B-7).
const MaxMIDI = 12*8 + 10 // A#7

// Table returns the frequency register values of the notes C-0 to A#7 (MIDI
// 12 to 106) at a clock: the PAL and NTSC note tables.
func Table(clock float64) [95]uint16 {
	var t [95]uint16
	for i := range t {
		t[i] = FreqFor(12+i, clock)
	}
	return t
}

// The envelope times of the chip in milliseconds, from the data sheet (the
// time to rise to the peak for the attack, to fall to the sustain level, or
// from it to zero for the decay and release, at the 1 MHz clock).
var (
	attackMs       = [16]int{2, 8, 16, 24, 38, 56, 68, 80, 100, 250, 500, 800, 1000, 3000, 5000, 8000}
	decayReleaseMs = [16]int{6, 24, 48, 72, 114, 168, 204, 240, 300, 750, 1500, 2400, 3000, 9000, 15000, 24000}
)

// AttackMs is the attack time of a value 0..15 in milliseconds.
func AttackMs(v byte) int { return attackMs[v&15] }

// DecayMs is the decay or release time of a value 0..15 in milliseconds.
func DecayMs(v byte) int { return decayReleaseMs[v&15] }

// Hex returns the 25 writable registers as hex, 8 to a row, with the address
// of the first of each row for a chip at base ("D400: 01 02 ...").
func Hex(regs [32]byte, base uint16) []string {
	var rows []string
	for i := 0; i < Written; i += 8 {
		row := fmt.Sprintf("%04X:", base+uint16(i))
		for j := i; j < i+8 && j < Written; j++ {
			row += fmt.Sprintf(" %02X", regs[j])
		}
		rows = append(rows, row)
	}
	return rows
}
