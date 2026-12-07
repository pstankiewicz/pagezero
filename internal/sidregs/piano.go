package sidregs

import "strings"

// The two-row piano layout of the computer keyboard (the one trackers use).
// The lower row starts at the base C: Z S X D C V G B H N J M are one octave
// (C to B, the sharps are the keys of the row above that sit between them),
// and the comma, L, the period, the semicolon and the slash go on with C, C#,
// D, D# and E of the next octave. The upper row starts one octave up: Q 2 W 3
// E R 5 T 6 Y 7 U are C to B, and I 9 O 0 P go on with C to E. Names are those
// of Gio's key.Name: the upper-case character on the key.

// PianoLower and PianoUpper list the keys of the two rows, from the base C
// and from the C an octave above it, one entry per semitone (the sharps
// included, as the keys that play them).
var (
	PianoLower = [17]string{"Z", "S", "X", "D", "C", "V", "G", "B", "H", "N", "J", "M", ",", "L", ".", ";", "/"}
	PianoUpper = [17]string{"Q", "2", "W", "3", "E", "R", "5", "T", "6", "Y", "7", "U", "I", "9", "O", "0", "P"}
)

// keySemitone maps a key name to the semitones above the base C.
var keySemitone = func() map[string]int {
	m := map[string]int{}
	for i, k := range PianoLower {
		m[k] = i
	}
	for i, k := range PianoUpper {
		m[k] = 12 + i
	}
	return m
}()

// PianoKeys lists the key names of the layout.
func PianoKeys() []string {
	out := make([]string, 0, len(PianoLower)+len(PianoUpper))
	out = append(out, PianoLower[:]...)
	return append(out, PianoUpper[:]...)
}

// KeySemitone returns the semitones above the base C that a key plays.
func KeySemitone(name string) (int, bool) {
	n, ok := keySemitone[strings.ToUpper(name)]
	return n, ok
}

// Octave limits of the base C (C-0 is MIDI 12) and the default one.
const (
	MinOctave     = 0
	MaxOctave     = 6
	DefaultOctave = 3
)

// MIDIOf returns the MIDI note a key plays with the base C in the given
// octave (C-4 is 60), or false for a key outside the layout or a note the
// chip cannot make (above B-7).
func MIDIOf(name string, octave int) (int, bool) {
	s, ok := KeySemitone(name)
	if !ok {
		return 0, false
	}
	n := 12*(octave+1) + s
	if n < 12 || n > MaxMIDI {
		return 0, false
	}
	return n, true
}
