package sidplay

import (
	"time"

	"pagezero/internal/sid"
	"pagezero/internal/sidregs"
)

// Instrument is the sound the SID keyboard plays: what is written to the
// registers of a voice when a key goes down, and to the filter and volume
// registers. The values are the register fields, not the register bytes.
type Instrument struct {
	// Wave holds the waveform bits as in the control register: sidregs.CtlTri,
	// CtlSaw, CtlPulse and CtlNoise.
	Wave byte
	// Ring and Sync set the control register bits of the same names.
	Ring, Sync bool
	// PW is the pulse width, 0..4095.
	PW uint16
	// Attack, Decay, Sustain and Release are 0..15.
	Attack, Decay, Sustain, Release byte
	// Filter routes the three voices through the filter; Mode holds the
	// filter mode bits (sidregs.ModeLP, ModeBP, ModeHP); Cutoff is 0..2047,
	// Resonance 0..15 and Volume 0..15.
	Filter    bool
	Mode      byte
	Cutoff    uint16
	Resonance byte
	Volume    byte
}

// DefaultInstrument is a pulse wave with a short envelope, the filter off.
func DefaultInstrument() Instrument {
	return Instrument{Wave: sidregs.CtlPulse, PW: 0x800, Attack: 0, Decay: 9, Sustain: 8, Release: 6, Mode: sidregs.ModeLP, Cutoff: 1024, Volume: 15}
}

// Write is one register write the keyboard made: chip 0, a register, a value.
type Write struct {
	Reg byte
	Val byte
}

// maxWrites is how many of the last writes the keyboard remembers.
const maxWrites = 48

// IdleAfter is how long after the last key was let go the keyboard pauses its
// engine and the audio (the envelopes have long finished); the next key
// resumes it.
const IdleAfter = 3 * time.Second

// Keyboard plays notes on a live chip. It runs the silent tune on an engine,
// writes the registers of the instrument by hand, and shows what it wrote.
type Keyboard struct {
	deps Deps

	// Video and Model are the clock and the chip of the keyboard.
	Video sid.VideoStandard
	Model sid.ModelChoice
	// Octave is the octave of the lower row's C (sidregs.MinOctave to
	// MaxOctave).
	Octave int
	Inst   Instrument

	eng *sid.Engine
	pl  *sid.Player
	out Output

	voices [3]kvoice
	held   map[string]int // key -> voice
	tick   int            // allocation counter
	idleAt time.Time      // when to pause; zero while a key is down or paused
	// wFrames and wTag make write wait that many frames and be cancellable
	// (see Player.WriteSIDAfter); zero for an immediate write.
	wFrames, wTag int
	// pend holds the writes of one action (a key, an instrument change) until
	// flush queues them on the player as one batch.
	pend []sid.RegWrite
	log  []Write
	err  error
}

type kvoice struct {
	key   string
	midi  int
	gate  bool
	since int
}

// NewKeyboard makes a keyboard that is off.
func NewKeyboard(d Deps) *Keyboard {
	return &Keyboard{deps: d, Octave: sidregs.DefaultOctave, Inst: DefaultInstrument(), held: map[string]int{}}
}

// Active reports whether the engine exists.
func (k *Keyboard) Active() bool { return k.pl != nil }

// Playing reports whether the engine and the audio run now.
func (k *Keyboard) Playing() bool { return k.pl != nil && k.pl.State() == sid.Playing }

// Err is the last problem, or nil.
func (k *Keyboard) Err() error { return k.err }

// PAL says whether the keyboard is on PAL timing.
func (k *Keyboard) PAL() bool { return k.Video != sid.VideoNTSC }

// Clock is the clock of the chip in Hz.
func (k *Keyboard) Clock() float64 {
	if k.PAL() {
		return sidregs.ClockPAL
	}
	return sidregs.ClockNTSC
}

// Model6581 says whether the chip is a 6581 (else an 8580).
func (k *Keyboard) Model6581() bool { return k.Model != sid.Force8580 }

// Start makes the engine and the player, starts the silent tune and writes the
// instrument's global registers. It does nothing when already started.
func (k *Keyboard) Start() error {
	if k.pl != nil {
		return nil
	}
	k.err = nil
	clock := sid.ClockOnlyPAL
	if !k.PAL() {
		clock = sid.ClockOnlyNTSC
	}
	flag := sid.Model6581Only
	if !k.Model6581() {
		flag = sid.Model8580Only
	}
	eng, err := sid.NewEngine(sid.SilentTune(clock, flag), sid.Config{
		SampleRate: SampleRate, Channels: 2, NewChip: k.deps.NewChip,
	})
	if err != nil {
		k.err = err
		return err
	}
	if k.out == nil {
		out, err := k.deps.output()
		if err != nil {
			eng.Close()
			k.err = err
			return err
		}
		k.out = out
	}
	pl, err := sid.NewPlayer(eng, k.out)
	if err != nil {
		eng.Close()
		k.err = err
		return err
	}
	k.eng, k.pl = eng, pl
	if err := pl.Play(1); err != nil {
		k.drop()
		k.err = err
		return err
	}
	k.voices = [3]kvoice{}
	k.held = map[string]int{}
	k.writeGlobals()
	k.flush()
	return nil
}

// drop frees the engine and the player.
func (k *Keyboard) drop() {
	if k.pl != nil {
		k.pl.Stop()
		k.pl = nil
	}
	if k.eng != nil {
		k.eng.Close()
		k.eng = nil
	}
}

// Stop ends the keyboard: no engine, no audio thread.
func (k *Keyboard) Stop() {
	k.drop()
	k.idleAt = time.Time{}
	k.held = map[string]int{}
	k.voices = [3]kvoice{}
	if k.out != nil {
		k.out.Stop()
	}
}

// Close stops and frees the audio device too.
func (k *Keyboard) Close() {
	k.Stop()
	if k.out != nil {
		k.out.Close()
		k.out = nil
	}
}

// Restart applies a changed Video or Model: the engine is made again.
func (k *Keyboard) Restart() error {
	if k.pl == nil {
		return nil
	}
	k.Stop()
	return k.Start()
}

// write adds a register write to the batch of the action; flush sends it.
func (k *Keyboard) write(reg, v byte) {
	if k.pl == nil {
		return
	}
	k.pend = append(k.pend, sid.RegWrite{Reg: reg, Val: v, Frames: k.wFrames, Tag: k.wTag})
}

// flush queues the writes of the action on the player as one batch, so the
// chip gets every register of a note between the same two frames and never
// plays a frame of a half-written voice.
func (k *Keyboard) flush() {
	ws := k.pend
	k.pend = k.pend[:0]
	if len(ws) == 0 || k.pl == nil {
		return
	}
	if err := k.pl.WriteSIDs(ws); err != nil {
		k.err = err
		return
	}
	for _, w := range ws {
		if len(k.log) >= maxWrites {
			k.log = append(k.log[:0], k.log[len(k.log)-maxWrites+1:]...)
		}
		k.log = append(k.log, Write{w.Reg, w.Val})
	}
}

// Writes returns the last register writes, oldest first.
func (k *Keyboard) Writes() []Write { return append([]Write(nil), k.log...) }

// Snapshot is the registers of the chip as the engine has them.
func (k *Keyboard) Snapshot() sid.Snapshot {
	if k.pl == nil {
		return sid.Snapshot{}
	}
	return k.pl.Snapshot()
}

func (k *Keyboard) ctl(on bool) byte {
	c := k.Inst.Wave
	if k.Inst.Ring {
		c |= sidregs.CtlRing
	}
	if k.Inst.Sync {
		c |= sidregs.CtlSync
	}
	if on {
		c |= sidregs.CtlGate
	}
	return c
}

// writeGlobals writes the filter and volume registers.
func (k *Keyboard) writeGlobals() {
	in := k.Inst
	k.write(sidregs.RegFCLo, byte(in.Cutoff&7))
	k.write(sidregs.RegFCHi, byte(in.Cutoff>>3))
	route := byte(0)
	if in.Filter {
		route = 7
	}
	k.write(sidregs.RegResFilt, in.Resonance<<4|route)
	k.write(sidregs.RegModeVol, in.Mode&0x70|in.Volume&15)
}

// writeVoice writes the registers of a voice that do not change with the note.
func (k *Keyboard) writeVoice(v int, gate bool) {
	in := k.Inst
	b := byte(7 * v)
	k.write(b+sidregs.RegPWLo, byte(in.PW))
	k.write(b+sidregs.RegPWHi, byte(in.PW>>8)&15)
	k.write(b+sidregs.RegAD, in.Attack<<4|in.Decay&15)
	k.write(b+sidregs.RegSR, in.Sustain<<4|in.Release&15)
	k.write(b+sidregs.RegControl, k.ctl(gate))
}

// SetInstrument changes the sound. The globals and the voices that sound now
// follow at once; a note that is down keeps its pitch.
func (k *Keyboard) SetInstrument(in Instrument) {
	in.PW &= 0xFFF
	in.Attack, in.Decay, in.Sustain, in.Release = in.Attack&15, in.Decay&15, in.Sustain&15, in.Release&15
	in.Resonance, in.Volume = in.Resonance&15, in.Volume&15
	in.Cutoff &= 0x7FF
	k.Inst = in
	if k.pl == nil {
		return
	}
	k.writeGlobals()
	for v := range k.voices {
		if k.voices[v].gate {
			// A restart that is still waiting is dropped: the voice sounds now.
			k.pl.CancelWrites(v + 1)
			k.writeVoice(v, true)
		}
	}
	k.flush()
}

// SetOctave moves the octave of the keys, within the limits.
func (k *Keyboard) SetOctave(o int) {
	k.Octave = min(max(o, sidregs.MinOctave), sidregs.MaxOctave)
}

// NoteOn plays the note of a key (a Gio key name) in the octave now. It
// starts the engine when it is not running, or resumes it after the idle
// pause. A key that is not in the piano layout, or one that is already down,
// does nothing. It returns the MIDI note, or false.
func (k *Keyboard) NoteOn(key string, now time.Time) (int, bool) {
	midi, ok := sidregs.MIDIOf(key, k.Octave)
	if !ok {
		return 0, false
	}
	key = upper(key)
	if _, down := k.held[key]; down {
		return midi, true
	}
	if k.pl == nil {
		if err := k.Start(); err != nil {
			return 0, false
		}
	}
	// A voice that is free (gate off) and, among those, the oldest; else the
	// oldest of all, which is stolen (see the restart below).
	v, best := 0, 0
	for i := range k.voices {
		score := k.voices[i].since
		if !k.voices[i].gate {
			score -= 1 << 30
		}
		if i == 0 || score < best {
			best, v = score, i
		}
	}
	k.pl.CancelWrites(v + 1) // a note of this voice that was still waiting to start
	b := byte(7 * v)
	if old := k.voices[v]; old.gate {
		delete(k.held, old.key)
		// A stolen voice is still gated. The envelope only restarts on a rising
		// gate, and the gate must have been seen low by the chip, so this is the
		// hard restart of trackers: now the gate goes off with sustain 0 and
		// release 0 (the level falls to zero in 6 ms), and one frame later
		// (20 ms) the new note is written and the gate goes on.
		k.write(b+sidregs.RegSR, 0)
		k.write(b+sidregs.RegControl, k.ctl(false))
		k.wFrames, k.wTag = 1, v+1
	}
	k.tick++
	k.voices[v] = kvoice{key: key, midi: midi, gate: true, since: k.tick}
	k.held[key] = v
	f := sidregs.FreqFor(midi, k.Clock())
	k.write(b+sidregs.RegFreqLo, byte(f))
	k.write(b+sidregs.RegFreqHi, byte(f>>8))
	k.writeVoice(v, true)
	k.wFrames, k.wTag = 0, 0
	k.flush()
	k.idleAt = time.Time{}
	if k.pl.State() == sid.Paused {
		if err := k.pl.Resume(); err != nil {
			k.err = err
		}
	}
	return midi, true
}

// NoteOff releases the note of a key.
func (k *Keyboard) NoteOff(key string, now time.Time) {
	key = upper(key)
	v, down := k.held[key]
	if !down || k.pl == nil {
		return
	}
	delete(k.held, key)
	k.voices[v].gate = false
	k.pl.CancelWrites(v + 1) // a restart that has not happened yet does not happen
	k.write(byte(7*v)+sidregs.RegControl, k.ctl(false))
	k.flush()
	if len(k.held) == 0 {
		k.idleAt = now.Add(IdleAfter)
	}
}

// AllOff releases every note.
func (k *Keyboard) AllOff(now time.Time) {
	for key := range k.held {
		k.NoteOff(key, now)
	}
}

// Held lists the MIDI notes that are down.
func (k *Keyboard) Held() []int {
	var out []int
	for _, v := range k.voices {
		if v.gate {
			out = append(out, v.midi)
		}
	}
	return out
}

// Maintain pauses the engine and the audio once nothing has been played for
// IdleAfter. It reports whether the state changed.
func (k *Keyboard) Maintain(now time.Time) bool {
	if k.pl == nil || k.idleAt.IsZero() || now.Before(k.idleAt) {
		return false
	}
	k.idleAt = time.Time{}
	if k.pl.State() == sid.Playing {
		k.pl.Pause()
		return true
	}
	return false
}

func upper(key string) string {
	if len(key) == 1 && key[0] >= 'a' && key[0] <= 'z' {
		return string(key[0] - 32)
	}
	return key
}
