package sfx

import (
	"errors"
	"sync"
	"time"

	"pagezero/internal/sid"
)

// Audition plays one effect through an audio output, once: the exported
// player runs in the SID engine (see Tune) and the output is closed when the
// effect has ended, so nothing keeps running while the editor is idle. The
// output belongs to the audition: Stop closes it.
type Audition struct {
	mu     sync.Mutex
	p      *sid.Player
	eng    *sid.Engine
	frames int
	frame  time.Duration
	done   bool
}

// tail is how long the output is kept after the last frame, so that the
// buffered sound is heard.
const tail = 80 * time.Millisecond

// StartAudition plays effect index of the bank. out is a mono output at the
// engine's sample rate (48000 Hz); the audition stops and closes it at the end.
func StartAudition(b *Bank, index int, clock int, out sid.Output) (*Audition, error) {
	data, err := Tune(b, index, clock)
	if err != nil {
		return nil, err
	}
	tune, err := sid.Parse(data)
	if err != nil {
		return nil, err
	}
	cfg := sid.Config{SampleRate: out.SampleRate(), Channels: out.Channels(), Video: sid.VideoPAL}
	if clock == ClockNTSC {
		cfg.Video = sid.VideoNTSC
	}
	eng, err := sid.NewEngine(tune, cfg)
	if err != nil {
		return nil, err
	}
	p, err := sid.NewPlayer(eng, out)
	if err != nil {
		eng.Close()
		return nil, err
	}
	if err := p.Play(1); err != nil {
		p.Stop()
		eng.Close()
		return nil, err
	}
	return &Audition{p: p, eng: eng, frames: Frames(b.Effects[index]), frame: time.Duration(float64(time.Second) / eng.FrameRate())}, nil
}

// Frame is the frame of the effect being played.
func (a *Audition) Frame() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.done {
		return a.frames
	}
	return min(int(a.p.Position()/a.frame), a.frames)
}

// Poll stops the audition when the effect is over and reports whether it is
// still playing.
func (a *Audition) Poll() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.done {
		return false
	}
	if a.p.Err() != nil || a.p.Position() >= time.Duration(a.frames)*a.frame+tail {
		a.stopLocked()
		return false
	}
	return true
}

// Err is the error that ended the playback, if one did.
func (a *Audition) Err() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.p == nil {
		return errors.New("sfx: no player")
	}
	return a.p.Err()
}

// Stop ends the audition and closes the output. It is safe to call twice.
func (a *Audition) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopLocked()
}

func (a *Audition) stopLocked() {
	if a.done {
		return
	}
	a.done = true
	a.p.Stop()
	a.eng.Close()
}
