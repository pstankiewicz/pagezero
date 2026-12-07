package io

import "strconv"

// SID is the sound chip, $D400-$D41C, repeated every 32 bytes up to $D7FF.
// Registers $D400-$D418 are write-only: a read gives the last value on the
// bus, not what was written.
var SID = &Chip{Name: "SID", Base: 0xD400, Last: 0xD7FF, Period: 32, Regs: sidRegs()}

func sidRegs() []Register {
	r := make([]Register, 0, 0x1D)
	add := func(name, desc string, access Access, fields []Field) {
		r = append(r, Register{Addr: 0xD400 + uint16(len(r)), Name: name, Desc: desc, Access: access, Fields: fields})
	}
	for v := 1; v <= 3; v++ {
		s := strconv.Itoa(v)
		add("FRELO"+s, "Voice "+s+" frequency, low byte", WriteOnly, whole("FREQ", "Frequency low byte (16-bit value = Hz * 16777216 / clock)"))
		add("FREHI"+s, "Voice "+s+" frequency, high byte", WriteOnly, whole("FREQ", "Frequency high byte"))
		add("PWLO"+s, "Voice "+s+" pulse width, low byte", WriteOnly, whole("PW", "Pulse width low byte (12-bit value, 4095 = 100%)"))
		add("PWHI"+s, "Voice "+s+" pulse width, high nybble", WriteOnly, []Field{num(0, 4, "PW", "Pulse width bits 8-11")})
		add("VCREG"+s, "Voice "+s+" control: gate, sync, ring modulation, test, waveform", WriteOnly, []Field{
			flag(0, "GATE", "1 starts the attack-decay-sustain phase, 0 starts the release"),
			flag(1, "SYNC", "Hard-sync this oscillator to the previous voice"),
			flag(2, "RING", "Ring-modulate the triangle output with the previous voice"),
			flag(3, "TEST", "Hold and reset the oscillator"),
			flag(4, "TRI", "Triangle waveform"),
			flag(5, "SAW", "Sawtooth waveform"),
			flag(6, "PULSE", "Pulse waveform"),
			flag(7, "NOISE", "Noise waveform"),
		})
		add("ATDCY"+s, "Voice "+s+" attack and decay", WriteOnly, []Field{
			{Name: "DECAY", Shift: 0, Width: 4, Desc: "Decay time", Text: func(v uint8) string { return strconv.Itoa(int(v)) + " (" + msText(DecayMS[v&15]) + ")" }},
			{Name: "ATTACK", Shift: 4, Width: 4, Desc: "Attack time", Text: func(v uint8) string { return strconv.Itoa(int(v)) + " (" + msText(AttackMS[v&15]) + ")" }},
		})
		add("SUREL"+s, "Voice "+s+" sustain and release", WriteOnly, []Field{
			{Name: "RELEASE", Shift: 0, Width: 4, Desc: "Release time", Text: func(v uint8) string { return strconv.Itoa(int(v)) + " (" + msText(DecayMS[v&15]) + ")" }},
			num(4, 4, "SUSTAIN", "Sustain level (0-15)"),
		})
	}
	add("CUTLO", "Filter cutoff, low 3 bits", WriteOnly, []Field{num(0, 3, "FC", "Cutoff bits 0-2")})
	add("CUTHI", "Filter cutoff, high 8 bits", WriteOnly, whole("FC", "Cutoff bits 3-10"))
	add("RESON", "Filter resonance and routing", WriteOnly, []Field{
		flag(0, "FILT1", "Route voice 1 through the filter"),
		flag(1, "FILT2", "Route voice 2 through the filter"),
		flag(2, "FILT3", "Route voice 3 through the filter"),
		flag(3, "FILTEX", "Route the external input through the filter"),
		num(4, 4, "RES", "Resonance (0-15)"),
	})
	add("SIGVOL", "Volume and filter mode", WriteOnly, []Field{
		num(0, 4, "VOL", "Master volume (0-15)"),
		flag(4, "LP", "Low-pass filter"),
		flag(5, "BP", "Band-pass filter"),
		flag(6, "HP", "High-pass filter"),
		flag(7, "3OFF", "Disconnect voice 3 from the output"),
	})
	add("POTX", "Paddle X position", ReadOnly, whole("POTX", "Paddle X"))
	add("POTY", "Paddle Y position", ReadOnly, whole("POTY", "Paddle Y"))
	add("OSC3", "Voice 3 oscillator output (random numbers with the noise waveform)", ReadOnly, whole("OSC3", "Upper 8 bits of the voice 3 waveform"))
	add("ENV3", "Voice 3 envelope output", ReadOnly, whole("ENV3", "Voice 3 envelope level"))
	return r
}

// AttackMS are the attack times in milliseconds for values 0-15 (from the
// SID data sheet).
var AttackMS = [16]int{2, 8, 16, 24, 38, 56, 68, 80, 100, 250, 500, 800, 1000, 3000, 5000, 8000}

// DecayMS are the decay and release times in milliseconds for values 0-15.
var DecayMS = [16]int{6, 24, 48, 72, 114, 168, 204, 240, 300, 750, 1500, 2400, 3000, 9000, 15000, 24000}

func msText(ms int) string {
	if ms >= 1000 {
		return strconv.Itoa(ms/1000) + "." + strconv.Itoa(ms%1000/100) + " s"
	}
	return strconv.Itoa(ms) + " ms"
}

// The SID clocks, in Hz.
const (
	ClockPAL  = 985248
	ClockNTSC = 1022730
)

var waveNames = [16]string{
	"none", "triangle", "sawtooth", "triangle+sawtooth", "pulse", "triangle+pulse",
	"sawtooth+pulse", "triangle+sawtooth+pulse", "noise", "noise+triangle (locks up)",
	"noise+sawtooth (locks up)", "noise+triangle+sawtooth (locks up)", "noise+pulse (locks up)",
	"noise+triangle+pulse (locks up)", "noise+sawtooth+pulse (locks up)", "noise+triangle+sawtooth+pulse (locks up)",
}

// Waveform names the waveform bits (4-7) of a voice control register.
func Waveform(control byte) string { return waveNames[control>>4] }

// Voice is a decoded SID voice. The values come from write-only registers, so
// they are only as good as the caller's record of what was written.
type Voice struct {
	Freq       uint16
	PulseWidth uint16 // 12 bits
	Control    byte
	Waveform   string
	Gate       bool
	Sync       bool
	Ring       bool
	Test       bool
	Attack     uint8
	Decay      uint8
	Sustain    uint8
	Release    uint8
}

// DecodeVoice decodes voice n (0-2) from regs, the SID registers from $D400.
// Missing registers read as zero.
func DecodeVoice(regs []byte, n int) Voice {
	at := func(i int) byte {
		if i >= 0 && i < len(regs) {
			return regs[i]
		}
		return 0
	}
	b := 7 * (n % 3)
	ctl := at(b + 4)
	return Voice{
		Freq:       uint16(at(b)) | uint16(at(b+1))<<8,
		PulseWidth: uint16(at(b+2)) | uint16(at(b+3)&15)<<8,
		Control:    ctl,
		Waveform:   Waveform(ctl),
		Gate:       ctl&1 != 0,
		Sync:       ctl&2 != 0,
		Ring:       ctl&4 != 0,
		Test:       ctl&8 != 0,
		Attack:     at(b+5) >> 4,
		Decay:      at(b+5) & 15,
		Sustain:    at(b+6) >> 4,
		Release:    at(b+6) & 15,
	}
}

// Hz is the oscillator frequency for a SID clock in Hz (ClockPAL or ClockNTSC).
func (v Voice) Hz(clock int) float64 { return float64(v.Freq) * float64(clock) / 16777216 }

// PulseDuty is the pulse width as a percentage.
func (v Voice) PulseDuty() float64 { return float64(v.PulseWidth) * 100 / 4096 }

// AttackMS, DecayMS and ReleaseMS are the envelope times in milliseconds.
func (v Voice) AttackMS() int { return AttackMS[v.Attack&15] }

// DecayMS is the decay time in milliseconds.
func (v Voice) DecayMS() int { return DecayMS[v.Decay&15] }

// ReleaseMS is the release time in milliseconds.
func (v Voice) ReleaseMS() int { return DecayMS[v.Release&15] }

// Filter is the decoded filter and volume section ($D415-$D418).
type Filter struct {
	Cutoff    uint16 // 11 bits
	Resonance uint8
	Voice     [3]bool // routed through the filter
	External  bool
	LowPass   bool
	BandPass  bool
	HighPass  bool
	Voice3Off bool
	Volume    uint8
}

// DecodeFilter decodes the filter from regs, the SID registers from $D400.
func DecodeFilter(regs []byte) Filter {
	at := func(i int) byte {
		if i < len(regs) {
			return regs[i]
		}
		return 0
	}
	res, mode := at(0x17), at(0x18)
	return Filter{
		Cutoff:    uint16(at(0x15)&7) | uint16(at(0x16))<<3,
		Resonance: res >> 4,
		Voice:     [3]bool{res&1 != 0, res&2 != 0, res&4 != 0},
		External:  res&8 != 0,
		LowPass:   mode&0x10 != 0,
		BandPass:  mode&0x20 != 0,
		HighPass:  mode&0x40 != 0,
		Voice3Off: mode&0x80 != 0,
		Volume:    mode & 15,
	}
}
