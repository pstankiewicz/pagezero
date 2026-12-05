package sid

import "errors"

// The per-voice oscilloscope.
//
// reSIDfp mixes the three voices inside the chip. PageZero's copy of the
// library has a small patch (third_party/README.md, "VoiceTap"): while the tap
// is on, the filter hands the values of the three voices, which it computes
// for every cycle anyway, to a per-sample mean, and the chip puts one value
// per voice next to every audio sample it makes. So the scope blocks have
// exactly the length of the audio of the frame, they are exact whenever the
// scope is switched on (the tap reads the running chip, nothing is copied or
// replayed), and while the tap is off the chip does one pointer test per cycle.
//
// What the scope shows is the voice as the mixer receives it: waveform times
// envelope with the chip's DAC nonlinearities, before the filter (even when the
// voice is routed through it) and before the master volume, with the voice's
// silence level taken out, as 16-bit samples at the sample rate of the engine.
// A voice muted for the audio (SetVoiceMute) is silent here too, because the
// mute works on the chip's registers.

// ScopeFrame is the oscilloscope data of one frame: for each SID chip, the
// samples of each of its three voices, at the sample rate of the engine, one
// per audio sample of the frame. The slices belong to the engine and are valid
// until the next RunFrame; use Clone to keep them. A SID without a scope has
// empty slices.
type ScopeFrame struct {
	// Frame is the number of frames run when the blocks were made.
	Frame int
	// SIDs holds one entry per chip, each with the three voices.
	SIDs [][3][]int16
}

// ErrScopeUnavailable is returned by SetScope when the engine is closed.
var ErrScopeUnavailable = errors.New("sid: the engine is closed")

// ScopeAttached reports whether the scope is on for any SID.
func (e *Engine) ScopeAttached() bool { return e.scope }

// ScopeMask returns the SIDs that have the scope on, bit i for chip i.
func (e *Engine) ScopeMask() uint16 {
	var m uint16
	for i, d := range e.m.sids {
		if d.scope {
			m |= 1 << i
		}
	}
	return m
}

// AttachScope turns the scope on for every SID of the tune.
func (e *Engine) AttachScope() error { return e.SetScope(1<<len(e.m.sids) - 1) }

// DetachScope turns the scope off.
func (e *Engine) DetachScope() { _ = e.SetScope(0) }

// SetScope turns the scope on for the SIDs in mask (bit i is chip i) and off
// for the others. It can be called at any time between frames and is exact
// from that moment. Bits beyond the chips of the tune are ignored.
func (e *Engine) SetScope(mask uint16) error {
	if len(e.m.sids) == 0 {
		return ErrScopeUnavailable
	}
	for i, d := range e.m.sids {
		want := mask>>i&1 != 0
		if want == d.scope {
			continue
		}
		if err := d.chip.SetScope(want); err != nil {
			return err
		}
		d.scope = want
		d.scopeOut = [3][]int16{}
	}
	e.scope = e.ScopeMask() != 0
	return nil
}

// Scope returns the oscilloscope blocks of the last frame run. It is empty
// while no scope is on.
func (e *Engine) Scope() ScopeFrame {
	f := ScopeFrame{Frame: e.frame}
	if !e.scope {
		return f
	}
	f.SIDs = make([][3][]int16, len(e.m.sids))
	for i, d := range e.m.sids {
		if d.scope {
			f.SIDs[i] = d.scopeOut
		}
	}
	return f
}

// resetScopeBlocks empties the blocks at the start of a frame.
func (e *Engine) resetScopeBlocks() {
	for _, d := range e.m.sids {
		if d.scope {
			for v := range d.scopeOut {
				d.scopeOut[v] = d.scopeOut[v][:0]
			}
		}
	}
}

// Clone returns a copy of the frame that does not share memory with the
// engine.
func (f ScopeFrame) Clone() ScopeFrame {
	c := ScopeFrame{Frame: f.Frame}
	if f.SIDs == nil {
		return c
	}
	c.SIDs = make([][3][]int16, len(f.SIDs))
	for i := range f.SIDs {
		for v := 0; v < 3; v++ {
			c.SIDs[i][v] = append([]int16(nil), f.SIDs[i][v]...)
		}
	}
	return c
}
