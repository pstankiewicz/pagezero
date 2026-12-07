// Package sfx is the sound effects editor's model: an effect is a few SID
// parameters (waveform, ADSR, pulse width with modulation, filter, arpeggio,
// slide) laid out on a frame axis. Render turns an effect into the register
// writes of every frame; that list is what is heard in the editor and what
// the exported players write, so the two cannot differ.
//
// Effects live in a text file (see file.go), are validated and capped, and
// export as data plus a small player for assembler, C and BASIC (export.go).
// Nothing here runs by itself and nothing touches audio: playing an effect is
// the caller's (see Tune).
package sfx

import (
	"fmt"
	"strings"
)

// Limits. They bound the file, the effects and the exported data.
const (
	MaxFileSize  = 256 << 10
	MaxEffects   = 64
	MaxFrames    = 255
	MaxWaveSteps = 32
	MaxArp       = 8
	MaxNameLen   = 24
	MaxNote      = 95
)

// Waveform and control bits of a voice's control register ($D404).
const (
	Gate  = 0x01
	Sync  = 0x02
	Ring  = 0x04
	Tri   = 0x10
	Saw   = 0x20
	Pulse = 0x40
	Noise = 0x80
)

// Filter modes (bits of $D418 bits 4-6, here shifted down).
const (
	LP = 1
	BP = 2
	HP = 4
)

// WaveStep changes the waveform at a frame.
type WaveStep struct {
	Frame int
	Bits  byte // Tri|Saw|Pulse|Noise|Sync|Ring; never the gate
}

// PulseMod is the pulse width and how it moves. Speed is added to the width
// every frame (positive or negative); at Min or Max the direction reverses.
// With Speed 0 the width stays.
type PulseMod struct {
	Width int // 0..4095
	Speed int // -2048..2047 per frame
	Min   int
	Max   int
}

// FilterMod is the filter. Cutoff moves by Speed every frame.
type FilterMod struct {
	On        bool
	Mode      int // LP|BP|HP
	Resonance int // 0..15
	Cutoff    int // 0..2047
	Speed     int // -2048..2047 per frame
}

// Effect is one sound effect.
type Effect struct {
	Name   string
	Voice  int // 1..3
	Note   int // 0..MaxNote, C-0 is 0, A-4 is 57
	Length int // frames, 1..MaxFrames, with the release
	Gate   int // frames the gate is on, 1..Length
	// Wave holds the waveform changes in frame order; the first is at frame 0.
	Wave       []WaveStep
	A, D, S, R int // 0..15
	Pulse      PulseMod
	Filter     FilterMod
	Arp        []int // semitone offsets added to Note, -48..48
	ArpSpeed   int   // frames per step, 1..16
	Slide      int   // frequency units added per frame, -4096..4095
	Volume     int   // 0..15; 0 leaves $D418 alone unless the filter is on (then 15)
}

// New returns a plain effect: a short pulse blip.
func New(name string) Effect {
	return Effect{
		Name: name, Voice: 3, Note: 60, Length: 16, Gate: 4,
		Wave: []WaveStep{{0, Pulse}},
		A:    0, D: 6, S: 0, R: 4,
		Pulse:    PulseMod{Width: 2048, Min: 256, Max: 3840},
		Filter:   FilterMod{Mode: LP, Cutoff: 1024},
		ArpSpeed: 1,
		Volume:   15,
	}
}

// Bank is a set of effects, the content of one file.
type Bank struct {
	Effects []Effect
}

// A Problem says what is wrong with a field of an effect. Key is the ID of a
// localized message (the UI words it), Arg its value and Message the English
// text.
type Problem struct {
	Effect  string // effect name, "" for the file
	Field   string
	Key     string
	Arg     string
	Message string
}

func (p Problem) Error() string {
	where := p.Field
	if p.Effect != "" {
		where = p.Effect + "." + p.Field
	}
	if where == "" {
		return p.Message
	}
	return where + ": " + p.Message
}

// ValidName reports whether s is an effect name: a lower case identifier
// (it is a label in the exported code).
func ValidName(s string) bool {
	if s == "" || len(s) > MaxNameLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c == '_' || i > 0 && c >= '0' && c <= '9' {
			continue
		}
		return false
	}
	return true
}

// Validate checks every field of the effect and returns the problems.
func (e *Effect) Validate() []Problem {
	var out []Problem
	bad := func(field, arg, format string, a ...any) {
		out = append(out, Problem{Effect: e.Name, Field: field, Key: "sfx_err_range", Arg: field + ": " + arg, Message: fmt.Sprintf(format, a...)})
	}
	rng := func(field string, v, lo, hi int) {
		if v < lo || v > hi {
			bad(field, fmt.Sprintf("%d..%d", lo, hi), "%d is outside %d to %d", v, lo, hi)
		}
	}
	if !ValidName(e.Name) {
		out = append(out, Problem{Effect: e.Name, Field: "name", Key: "sfx_err_name", Arg: e.Name,
			Message: fmt.Sprintf("invalid effect name %q (lower case letters, digits and '_', at most %d)", e.Name, MaxNameLen)})
	}
	rng("voice", e.Voice, 1, 3)
	rng("note", e.Note, 0, MaxNote)
	rng("length", e.Length, 1, MaxFrames)
	rng("gate", e.Gate, 1, max(e.Length, 1))
	rng("attack", e.A, 0, 15)
	rng("decay", e.D, 0, 15)
	rng("sustain", e.S, 0, 15)
	rng("release", e.R, 0, 15)
	rng("pulse.width", e.Pulse.Width, 0, 4095)
	rng("pulse.speed", e.Pulse.Speed, -2048, 2047)
	rng("pulse.min", e.Pulse.Min, 0, 4095)
	rng("pulse.max", e.Pulse.Max, 0, 4095)
	if e.Pulse.Min > e.Pulse.Max {
		bad("pulse.min", "<= max", "the minimum is above the maximum")
	}
	rng("filter.mode", e.Filter.Mode, 0, 7)
	rng("filter.resonance", e.Filter.Resonance, 0, 15)
	rng("filter.cutoff", e.Filter.Cutoff, 0, 2047)
	rng("filter.speed", e.Filter.Speed, -2048, 2047)
	rng("slide", e.Slide, -4096, 4095)
	rng("volume", e.Volume, 0, 15)
	rng("arpeggio.speed", e.ArpSpeed, 1, 16)
	if len(e.Arp) > MaxArp {
		bad("arpeggio.steps", fmt.Sprintf("at most %d", MaxArp), "too many arpeggio steps")
	}
	for _, a := range e.Arp {
		rng("arpeggio.steps", a, -48, 48)
	}
	if len(e.Wave) == 0 {
		out = append(out, Problem{Effect: e.Name, Field: "waveform", Key: "sfx_err_wave", Arg: "", Message: "the effect has no waveform"})
	}
	if len(e.Wave) > MaxWaveSteps {
		out = append(out, Problem{Effect: e.Name, Field: "waveform", Key: "sfx_err_wave", Arg: "", Message: "too many waveform steps"})
	}
	last := -1
	for i, w := range e.Wave {
		switch {
		case i == 0 && w.Frame != 0:
			out = append(out, Problem{Effect: e.Name, Field: "waveform", Key: "sfx_err_wave", Message: "the first waveform step must be at frame 0"})
		case w.Frame <= last && i > 0, w.Frame >= max(e.Length, 1):
			out = append(out, Problem{Effect: e.Name, Field: "waveform", Key: "sfx_err_wave", Arg: fmt.Sprint(w.Frame), Message: fmt.Sprintf("waveform step at frame %d is out of order or past the end", w.Frame)})
		}
		if w.Bits&Gate != 0 {
			out = append(out, Problem{Effect: e.Name, Field: "waveform", Key: "sfx_err_wave", Message: "a waveform step must not hold the gate bit"})
		}
		last = w.Frame
	}
	return out
}

// Clamp forces every field into its range. The editor calls it after a
// change so the effect is always valid.
func (e *Effect) Clamp() {
	cl := func(v *int, lo, hi int) { *v = min(max(*v, lo), hi) }
	cl(&e.Voice, 1, 3)
	cl(&e.Note, 0, MaxNote)
	cl(&e.Length, 1, MaxFrames)
	cl(&e.Gate, 1, e.Length)
	cl(&e.A, 0, 15)
	cl(&e.D, 0, 15)
	cl(&e.S, 0, 15)
	cl(&e.R, 0, 15)
	cl(&e.Pulse.Width, 0, 4095)
	cl(&e.Pulse.Speed, -2048, 2047)
	cl(&e.Pulse.Min, 0, 4095)
	cl(&e.Pulse.Max, e.Pulse.Min, 4095)
	cl(&e.Filter.Mode, 0, 7)
	cl(&e.Filter.Resonance, 0, 15)
	cl(&e.Filter.Cutoff, 0, 2047)
	cl(&e.Filter.Speed, -2048, 2047)
	cl(&e.Slide, -4096, 4095)
	cl(&e.Volume, 0, 15)
	cl(&e.ArpSpeed, 1, 16)
	if len(e.Arp) > MaxArp {
		e.Arp = e.Arp[:MaxArp]
	}
	for i := range e.Arp {
		cl(&e.Arp[i], -48, 48)
	}
	var steps []WaveStep
	for i, w := range e.Wave {
		w.Bits &^= Gate
		if i == 0 {
			w.Frame = 0
		} else if w.Frame <= steps[len(steps)-1].Frame || w.Frame >= e.Length {
			continue
		}
		steps = append(steps, w)
		if len(steps) == MaxWaveSteps {
			break
		}
	}
	if len(steps) == 0 {
		steps = []WaveStep{{0, Pulse}}
	}
	e.Wave = steps
}

// Clone returns a deep copy.
func (e Effect) Clone() Effect {
	e.Wave = append([]WaveStep(nil), e.Wave...)
	e.Arp = append([]int(nil), e.Arp...)
	return e
}

// WaveName words the bits of a waveform step: "pulse", "tri+saw", "noise
// sync".
func WaveName(bits byte) string {
	var p []string
	for _, w := range []struct {
		b byte
		n string
	}{{Tri, "tri"}, {Saw, "saw"}, {Pulse, "pulse"}, {Noise, "noise"}, {Sync, "sync"}, {Ring, "ring"}} {
		if bits&w.b != 0 {
			p = append(p, w.n)
		}
	}
	if len(p) == 0 {
		return "none"
	}
	return strings.Join(p, "+")
}

// ParseWave reads what WaveName writes.
func ParseWave(s string) (byte, bool) {
	var bits byte
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "none" {
		return 0, true
	}
	if s == "" {
		return 0, false
	}
	for _, p := range strings.Split(s, "+") {
		switch strings.TrimSpace(p) {
		case "tri":
			bits |= Tri
		case "saw":
			bits |= Saw
		case "pulse":
			bits |= Pulse
		case "noise":
			bits |= Noise
		case "sync":
			bits |= Sync
		case "ring":
			bits |= Ring
		default:
			return 0, false
		}
	}
	return bits, true
}
