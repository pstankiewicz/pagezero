package ide

import "testing"

func TestDecodeSID(t *testing.T) {
	regs := make([]byte, sidRegCount)
	// Voice 2: frequency $1234, pulse width $0ABC, pulse + gate, A=3 D=4 S=5 R=6.
	regs[7], regs[8] = 0x34, 0x12
	regs[9], regs[10] = 0xBC, 0x1A // the high nybble of the width register is not used
	regs[11] = 0x41
	regs[12], regs[13] = 0x34, 0x56
	// Filter: cutoff $7FF, resonance 9, voice 2 routed, low pass, volume 12.
	regs[0x15], regs[0x16] = 0x07, 0xFF
	regs[0x17] = 9<<4 | 2
	regs[0x18] = 0x10 | 12
	r := DecodeSID(0xD420, regs)
	v := r.Voices[1]
	if r.Addr != 0xD420 || v.Freq != 0x1234 || v.PulseWidth != 0x0ABC || !v.Gate || v.Waveform != "pulse" ||
		v.Attack != 3 || v.Decay != 4 || v.Sustain != 5 || v.Release != 6 {
		t.Errorf("%+v", v)
	}
	f := r.Filter
	if f.Cutoff != 0x7FF || f.Resonance != 9 || !f.Voice[1] || f.Voice[0] || !f.LowPass || f.Volume != 12 {
		t.Errorf("%+v", f)
	}
	// Short input is zero-filled and never panics.
	if r := DecodeSID(0xD400, []byte{1, 2}); r.Regs[0] != 1 || r.Voices[2].Freq != 0 {
		t.Errorf("%+v", r)
	}
}
