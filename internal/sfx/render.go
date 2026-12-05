package sfx

import "math"

// The SID clocks in Hz.
const (
	ClockPAL  = 985248
	ClockNTSC = 1022727
)

// Register codes of a Write. A code below $80 is a register of the effect's
// voice, counted from the voice's first register; a code with bit 7 set is a
// filter register: $80 is $D415, $81 $D416, $82 $D417 and $83 $D418.
const (
	RegFreqLo = 0
	RegFreqHi = 1
	RegPWLo   = 2
	RegPWHi   = 3
	RegCtl    = 4
	RegAD     = 5
	RegSR     = 6
	RegCutLo  = 0x80
	RegCutHi  = 0x81
	RegRes    = 0x82
	RegMode   = 0x83
)

// Write is a register write of a frame.
type Write struct {
	Reg byte // a register code, see above
	Val byte
}

// Addr returns the SID register (0 to 24, from $D400) a code names for an
// effect on voice 1 to 3.
func (w Write) Addr(voice int) int {
	if w.Reg&0x80 != 0 {
		return 0x15 + int(w.Reg&0x7F)
	}
	return (voice-1)*7 + int(w.Reg)
}

// Frame is one frame of a rendered effect: the writes the player makes and
// the values behind them for the editor's graphs.
type Frame struct {
	Writes []Write
	Freq   int  // the 16-bit frequency register
	Pulse  int  // the 12-bit pulse width
	Cutoff int  // the 11-bit filter cutoff, valid when the filter is on
	Ctl    byte // the control register value
}

// NoteFreq is the SID frequency register value of a note (C-0 is 0, A-4 is 57
// and 440 Hz) for a clock in Hz.
func NoteFreq(note int, clock int) int {
	if clock <= 0 {
		clock = ClockPAL
	}
	hz := 440 * math.Pow(2, float64(note-57)/12)
	return clampInt(int(math.Round(hz*16777216/float64(clock))), 0, 65535)
}

// NoteName words a note: "C-4", "F#2".
func NoteName(note int) string {
	names := [12]string{"C-", "C#", "D-", "D#", "E-", "F-", "F#", "G-", "G#", "A-", "A#", "B-"}
	if note < 0 {
		note = 0
	}
	return names[note%12] + string(rune('0'+note/12%10))
}

func clampInt(v, lo, hi int) int { return min(max(v, lo), hi) }

// voiceOrder is the order the registers of a voice are written in: the
// control register last, so the gate opens with the other values in place.
var voiceOrder = [7]byte{RegFreqLo, RegFreqHi, RegPWLo, RegPWHi, RegAD, RegSR, RegCtl}

// filterOrder is the order of the filter registers.
var filterOrder = [4]byte{RegCutLo, RegCutHi, RegRes, RegMode}

// Render computes every frame of the effect for a SID clock in Hz. Only the
// registers that changed since the previous frame are written (all that the
// effect uses, in the first frame), in a fixed order. The effect is clamped
// first, so a bad one still renders.
func Render(e Effect, clock int) []Frame {
	e = e.Clone()
	e.Clamp()
	frames := make([]Frame, e.Length)
	var last [256]int
	for i := range last {
		last[i] = -1
	}
	put := func(f *Frame, code byte, v int) {
		v &= 0xFF
		if last[code] != v {
			last[code] = v
			f.Writes = append(f.Writes, Write{code, byte(v)})
		}
	}
	pw, dir := e.Pulse.Width, 1
	step := 0
	for n := 0; n < e.Length; n++ {
		f := &frames[n]
		// Waveform of this frame.
		for step+1 < len(e.Wave) && e.Wave[step+1].Frame <= n {
			step++
		}
		bits := e.Wave[step].Bits
		ctl := bits
		if n < e.Gate {
			ctl |= Gate
		}
		// Frequency.
		note := e.Note
		if len(e.Arp) > 0 {
			note += e.Arp[(n/e.ArpSpeed)%len(e.Arp)]
		}
		freq := clampInt(NoteFreq(clampInt(note, 0, 127), clock)+e.Slide*n, 0, 65535)
		// Pulse width.
		if n > 0 && e.Pulse.Speed != 0 {
			pw += dir * e.Pulse.Speed
			switch {
			case pw > e.Pulse.Max:
				pw, dir = e.Pulse.Max, -dir
			case pw < e.Pulse.Min:
				pw, dir = e.Pulse.Min, -dir
			}
			pw = clampInt(pw, 0, 4095)
		}
		f.Freq, f.Pulse, f.Ctl = freq, pw, ctl
		put(f, RegFreqLo, freq&0xFF)
		put(f, RegFreqHi, freq>>8)
		put(f, RegPWLo, pw&0xFF)
		put(f, RegPWHi, pw>>8)
		put(f, RegAD, e.A<<4|e.D)
		put(f, RegSR, e.S<<4|e.R)
		put(f, RegCtl, int(ctl))
		// Filter and volume.
		if e.Filter.On {
			cut := clampInt(e.Filter.Cutoff+e.Filter.Speed*n, 0, 2047)
			f.Cutoff = cut
			vol := e.Volume
			if vol == 0 {
				vol = 15
			}
			put(f, RegCutLo, cut&7)
			put(f, RegCutHi, cut>>3)
			put(f, RegRes, e.Filter.Resonance<<4|1<<(e.Voice-1))
			put(f, RegMode, e.Filter.Mode<<4|vol)
		} else if e.Volume > 0 {
			put(f, RegMode, e.Volume)
		}
	}
	// The order inside a frame is the table order, not the order of the puts.
	for n := range frames {
		frames[n].Writes = sortWrites(frames[n].Writes)
	}
	return frames
}

func sortWrites(w []Write) []Write {
	if len(w) < 2 {
		return w
	}
	rank := func(c byte) int {
		for i, v := range voiceOrder {
			if v == c {
				return i
			}
		}
		for i, v := range filterOrder {
			if v == c {
				return 7 + i
			}
		}
		return 11
	}
	for i := 1; i < len(w); i++ {
		for j := i; j > 0 && rank(w[j].Reg) < rank(w[j-1].Reg); j-- {
			w[j], w[j-1] = w[j-1], w[j]
		}
	}
	return w
}

// Stream is the data an exported player reads for one effect: the number of
// frames, the voice slot (0 to 2), and for every frame the number of writes
// followed by a (code, value) pair for each. It is at most 2 + 255 *
// (1 + 2 * 11) bytes.
func Stream(e Effect, clock int) []byte {
	e = e.Clone()
	e.Clamp()
	fr := Render(e, clock)
	out := []byte{byte(len(fr)), byte(e.Voice - 1)}
	for _, f := range fr {
		out = append(out, byte(len(f.Writes)))
		for _, w := range f.Writes {
			out = append(out, w.Reg, w.Val)
		}
	}
	return out
}
