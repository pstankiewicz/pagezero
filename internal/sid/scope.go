package sid

import "errors"

// The per-voice oscilloscope.
//
// reSIDfp mixes the three voices inside the chip and does not expose them. A
// scope therefore uses three more chips for each SID, each of them playing
// one voice only: the other two voices are muted with the same mask the voice
// mute uses (gate and waveform bits cleared; the oscillators keep running, so
// sync and ring modulation still see their neighbours). Every register write
// and every clock step goes to these chips as well, so chip v of a SID makes
// what voice v alone sounds like, through the filter and the output stage of
// that SID, as a block of samples per frame.
//
// The chips exist only while a scope is attached: AttachScope makes them and
// copies the state of the main chip into them, so a scope can be attached in
// the middle of a song, and DetachScope closes them. SetScope picks which
// SIDs get chips. While detached the
// engine does no extra work. While attached a frame costs the emulation of
// three more chips per SID (on the machine of the benchmark, one frame of a
// one-SID tune takes about five times as long: BenchmarkEngineFrameScope). Seeking runs without the scope and attaches it
// again at the end.
//
// A scope attached in the middle of a song starts from the state of the main
// chip, which includes what the filter and the output stage still hold of the
// other voices. That memory fades away over about half a second (longer with a
// very low cutoff), during which the blocks carry a decaying offset; the
// frames say so in ScopeFrame.Settling. A scope attached at frame 0 is exact.
//
// The scope shows the voices as the tune plays them: the voice mutes of the
// audio do not apply to it.

// ScopeFrame is the oscilloscope data of one frame: for each SID chip, the
// samples of each of its three voices, at the sample rate of the engine. The
// slices belong to the engine and are valid until the next RunFrame; use
// Clone to keep them. The blocks of a frame can differ in length by a sample
// from each other and from the audio of the frame.
type ScopeFrame struct {
	// Frame is the number of frames run when the blocks were made.
	Frame int
	// SIDs holds one entry per chip, each with the three voices.
	SIDs [][3][]int16
	// Settling is true for the first ScopeSettleFrames frames of a scope
	// attached mid-song: the blocks are not yet what the voices alone make.
	Settling bool
}

// ScopeSettleFrames is how long a scope attached mid-song is Settling.
const ScopeSettleFrames = 30

// ErrScopeUnavailable is returned by AttachScope when the engine is closed.
var ErrScopeUnavailable = errors.New("sid: the engine is closed")

// ScopeAttached reports whether any scope chips exist.
func (e *Engine) ScopeAttached() bool { return e.scope }

// ScopeMask returns the SIDs that have scope chips, bit i for chip i.
func (e *Engine) ScopeMask() uint8 {
	var m uint8
	for i, d := range e.m.sids {
		if d.scope != nil {
			m |= 1 << i
		}
	}
	return m
}

// AttachScope makes the scope chips of every SID of the tune; see SetScope.
func (e *Engine) AttachScope() error { return e.SetScope(1<<len(e.m.sids) - 1) }

// SetScope makes the scope chips for the SIDs in mask (bit i is chip i) and
// closes those of the others. It can be called at any time between frames; a
// new chip continues from the state of its main chip. A scope costs the
// emulation of three more chips per SID, so a caller that shows one SID
// should ask for that one only. Bits beyond the chips of the tune are
// ignored. On an error nothing is attached.
func (e *Engine) SetScope(mask uint8) error {
	if len(e.m.sids) == 0 {
		return ErrScopeUnavailable
	}
	var made []int
	for i, d := range e.m.sids {
		if mask>>i&1 == 0 || d.scope != nil {
			continue
		}
		var set [3]scopeChip
		for v := 0; v < 3; v++ {
			chip, err := e.cfg.NewChip(e.models[i])
			if err == nil {
				set[v].chip = chip
				err = chip.SetSampling(e.clockHz, e.cfg.Resample, float64(e.rate))
			}
			if err == nil {
				err = chip.CopyStateFrom(d.chip)
			}
			if err != nil {
				closeScopeSet(&set)
				for _, j := range made {
					closeScopeSet(e.m.sids[j].scope)
					e.m.sids[j].scope = nil
				}
				return err
			}
			for j := 0; j < 3; j++ {
				chip.SetVoiceMute(j, j != v)
			}
		}
		d.scope = &set
		made = append(made, i)
	}
	for i, d := range e.m.sids {
		if mask>>i&1 == 0 && d.scope != nil {
			closeScopeSet(d.scope)
			d.scope = nil
		}
	}
	e.scope = e.ScopeMask() != 0
	if len(made) > 0 {
		e.scopeSettleEnd = 0
		if e.frame > 0 {
			e.scopeSettleEnd = e.frame + ScopeSettleFrames
		}
	}
	return nil
}

// closeScopeSet closes the chips that were made of a set.
func closeScopeSet(set *[3]scopeChip) {
	for i := range set {
		if set[i].chip != nil {
			set[i].chip.Close()
			set[i].chip = nil
		}
	}
}

// dropScope closes the scope chips of every SID.
func (e *Engine) dropScope() {
	for _, d := range e.m.sids {
		if d.scope != nil {
			closeScopeSet(d.scope)
			d.scope = nil
		}
	}
	e.scope = false
}

// DetachScope closes the scope chips; the engine goes back to the work of the
// main chips only.
func (e *Engine) DetachScope() { e.dropScope() }

// Scope returns the oscilloscope blocks of the last frame run. It is empty
// while no scope is attached.
func (e *Engine) Scope() ScopeFrame {
	f := ScopeFrame{Frame: e.frame}
	if !e.scope {
		return f
	}
	f.Settling = e.frame < e.scopeSettleEnd
	f.SIDs = make([][3][]int16, len(e.m.sids))
	for i, d := range e.m.sids {
		if d.scope == nil {
			continue
		}
		for v := 0; v < 3; v++ {
			f.SIDs[i][v] = d.scope[v].out
		}
	}
	return f
}

// resetScopeBlocks empties the blocks at the start of a frame.
func (e *Engine) resetScopeBlocks() {
	for _, d := range e.m.sids {
		if d.scope != nil {
			for v := range d.scope {
				d.scope[v].out = d.scope[v].out[:0]
			}
		}
	}
}

// Clone returns a copy of the frame that does not share memory with the
// engine.
func (f ScopeFrame) Clone() ScopeFrame {
	c := ScopeFrame{Frame: f.Frame, Settling: f.Settling}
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
