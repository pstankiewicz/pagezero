package sfx

// KeyboardPatch is the sound of the SID keyboard in plain numbers, so an
// effect can be made from it without this package knowing the keyboard.
type KeyboardPatch struct {
	// Wave holds the control register waveform bits (Tri, Saw, Pulse, Noise).
	Wave       byte
	Ring, Sync bool
	PW         int
	A, D, S, R int
	Filter     bool
	// Mode is the filter mode as LP, BP, HP bits (1, 2, 4).
	Mode      int
	Cutoff    int
	Resonance int
	Volume    int
}

// arpStep is the frames each recorded note is held in an effect made from a
// played sequence.
const arpStep = 4

// FromKeyboard makes an effect that sounds like the patch. midi are the notes
// played, in order (MIDI numbers, A-4 is 69): the first is the effect's note
// and a sequence becomes the arpeggio, so a short melody turns into a table
// of steps. Without notes the effect keeps the default note.
func FromKeyboard(name string, p KeyboardPatch, midi []int) Effect {
	e := New(name)
	e.Wave = []WaveStep{{0, p.Wave &^ Gate}}
	if p.Ring {
		e.Wave[0].Bits |= Ring
	}
	if p.Sync {
		e.Wave[0].Bits |= Sync
	}
	if e.Wave[0].Bits&(Tri|Saw|Pulse|Noise) == 0 {
		e.Wave[0].Bits |= Pulse
	}
	e.A, e.D, e.S, e.R = p.A, p.D, p.S, p.R
	e.Pulse.Width = p.PW
	e.Filter = FilterMod{On: p.Filter, Mode: p.Mode, Resonance: p.Resonance, Cutoff: p.Cutoff}
	if p.Mode == 0 {
		e.Filter.Mode = LP
	}
	e.Volume = p.Volume
	if len(midi) > 0 {
		// The effect scale starts at C-0, which is MIDI note 12.
		e.Note = midi[0] - 12
		if len(midi) > 1 {
			for _, m := range midi[:min(len(midi), MaxArp)] {
				e.Arp = append(e.Arp, m-midi[0])
			}
			e.ArpSpeed = arpStep
			e.Gate = len(e.Arp) * arpStep
			e.Length = e.Gate + 8
		}
	}
	// The pulse range of a new effect would hide a width outside it.
	e.Pulse.Min, e.Pulse.Max = min(e.Pulse.Min, e.Pulse.Width), max(e.Pulse.Max, e.Pulse.Width)
	e.Clamp()
	return e
}
