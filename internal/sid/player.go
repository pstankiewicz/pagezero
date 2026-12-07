package sid

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Output is where a Player sends audio: 16-bit samples at SampleRate, mono or
// interleaved stereo.
// internal/audio.Device is one; the tests use a fake.
type Output interface {
	SampleRate() int
	// Channels is the number of channels the output expects, 1 or 2; it must
	// be the engine's. Write and Buffered count interleaved samples.
	Channels() int
	// Write takes as many samples as fit without blocking and returns the
	// count.
	Write(samples []int16) int
	// Buffered is the number of samples waiting to be played.
	Buffered() int
	// Clear drops the waiting samples.
	Clear()
	// Start makes the output pull samples, opening it if needed. Pause stops
	// pulling and keeps it open. Stop closes it: nothing runs after.
	Start() error
	Pause()
	Stop()
}

// State is what a Player is doing.
type State int32

// Player states.
const (
	Stopped State = iota
	Playing
	Paused
)

func (s State) String() string {
	switch s {
	case Playing:
		return "playing"
	case Paused:
		return "paused"
	}
	return "stopped"
}

// DefaultBufferMs is how much audio a Player keeps ready in the output. With
// the output's own buffer of 30 ms the delay stays within 20 to 40 ms of
// what the tune does.
const DefaultBufferMs = 20

// Player runs an Engine in a goroutine in real time and feeds an Output. It
// is safe for concurrent use. While the Player is stopped or paused no
// goroutine of it runs, and Stop closes the output.
type Player struct {
	eng    *Engine
	out    Output
	target int // samples (all channels) to keep buffered in the output

	mu    sync.Mutex // serializes the control methods
	stop  chan struct{}
	done  chan struct{}
	state atomic.Int32
	errMu sync.Mutex
	err   error
	snap  atomic.Pointer[Snapshot]
	// The oscilloscope: scopeOn is what the caller asked for, scope is the
	// newest frame of blocks (a copy that nobody changes), scopeErr is why
	// the attach failed.
	scopeMask atomic.Uint32
	// Stereo placement requests: the Pan of each chip and the fold-down.
	pan      [MaxSIDs]atomic.Uint32
	fold     atomic.Bool
	scope    atomic.Pointer[ScopeFrame]
	scopeErr atomic.Pointer[error]
	// The scope history: the last ScopeHistoryMs of every voice of the chips
	// that have the scope on, filled by the goroutine, read by ScopeHistory.
	histMu sync.Mutex
	hist   ScopeFrame
	frame  atomic.Int64
	mute   [MaxSIDs]atomic.Uint32 // bit per voice, per chip
	seek   atomic.Int64           // frame to seek to plus one; 0: none
	loopTo atomic.Int64           // frames; 0: no loop
	loopAt atomic.Int64
	// Register writes asked for by the caller (WriteSID), applied between
	// frames by the goroutine that owns the engine.
	wrMu sync.Mutex
	wr   []sidWrite
	runs int64 // frames run since Play, for the delayed writes
}

// maxPendingWrites bounds the queue of WriteSID while no frame runs.
const maxPendingWrites = 4096

// NewPlayer connects an engine to an output. The engine's sample rate must be
// the output's. The Player does not own either: Close them yourself.
func NewPlayer(e *Engine, out Output) (*Player, error) {
	if e == nil || out == nil {
		return nil, errors.New("sid: a player needs an engine and an output")
	}
	if out.Channels() != e.Channels() {
		return nil, fmt.Errorf("sid: the output has %d channels, the engine makes %d", out.Channels(), e.Channels())
	}
	if out.SampleRate() != e.SampleRate() {
		return nil, fmt.Errorf("sid: the output runs at %d Hz, the engine at %d Hz", out.SampleRate(), e.SampleRate())
	}
	p := &Player{eng: e, out: out, target: e.SampleRate() * DefaultBufferMs / 1000 * e.Channels()}
	for i := range p.pan {
		p.pan[i].Store(uint32(e.pan[i]))
	}
	p.fold.Store(e.foldDown)
	return p, nil
}

// State returns what the player is doing.
func (p *Player) State() State { return State(p.state.Load()) }

// Err returns the error that stopped the player, if one did (a JAM in the
// tune, a chip failure, an output that would not start). Play clears it.
func (p *Player) Err() error {
	p.errMu.Lock()
	defer p.errMu.Unlock()
	return p.err
}

func (p *Player) setErr(err error) {
	p.errMu.Lock()
	p.err = err
	p.errMu.Unlock()
}

// Snapshot returns the registers as of the last frame played.
func (p *Player) Snapshot() Snapshot {
	if s := p.snap.Load(); s != nil {
		return *s
	}
	return Snapshot{}
}

// Position is the time played in the song (the frames run, not what has
// reached the speakers).
func (p *Player) Position() time.Duration {
	return time.Duration(float64(p.frame.Load()) / p.eng.FrameRate() * float64(time.Second))
}

func (p *Player) frameOf(d time.Duration) int64 {
	return int64(d.Seconds() * p.eng.FrameRate())
}

// Play starts a song (1-based) from the beginning.
func (p *Player) Play(song int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopWorker()
	p.out.Stop()
	p.out.Clear()
	p.setErr(nil)
	if err := p.eng.Start(song); err != nil {
		p.state.Store(int32(Stopped))
		return err
	}
	p.applyMutes()
	p.wrMu.Lock()
	p.wr, p.runs = nil, 0
	p.wrMu.Unlock()
	p.frame.Store(0)
	p.seek.Store(0)
	p.snap.Store(nil)
	p.scope.Store(nil)
	p.clearHistory()
	p.applyScope()
	p.startWorker()
	return nil
}

// Pause stops the output and the goroutine; Resume carries on from the same
// place. The output stays open.
func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.State() != Playing {
		return
	}
	p.stopWorker()
	p.out.Pause()
	p.state.Store(int32(Paused))
}

// Resume continues a paused song.
func (p *Player) Resume() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.State() != Paused {
		return nil
	}
	p.startWorker()
	return nil
}

// Stop ends playback and closes the output: nothing runs afterwards.
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopWorker()
	p.out.Stop()
	p.out.Clear()
	p.state.Store(int32(Stopped))
}

// SetVoiceMute mutes or unmutes voice 0..2 of chip 0..MaxSIDs-1.
func (p *Player) SetVoiceMute(sid, voice int, mute bool) {
	if sid < 0 || sid >= MaxSIDs || voice < 0 || voice > 2 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		old := p.mute[sid].Load()
		n := old &^ (1 << voice)
		if mute {
			n |= 1 << voice
		}
		if p.mute[sid].CompareAndSwap(old, n) {
			break
		}
	}
	if p.State() != Playing {
		p.applyMutes() // no worker runs: the engine is ours
	}
}

// VoiceMuted reports the mute state.
func (p *Player) VoiceMuted(sid, voice int) bool {
	if sid < 0 || sid >= MaxSIDs || voice < 0 || voice > 2 {
		return false
	}
	return p.mute[sid].Load()>>voice&1 != 0
}

// ScopeHistoryMs is how much of each voice ScopeHistory keeps.
const ScopeHistoryMs = 100

// ScopeHistory returns the last ScopeHistoryMs of the voices of the chips that
// have the scope on (fewer samples just after the scope was turned on or the
// song started), oldest first: the samples of the frames the player ran, joined,
// so a slow wave shows whole periods. Frame is the newest frame in it. The
// blocks are a copy. While the scope is off nothing is kept and the frame is
// empty.
func (p *Player) ScopeHistory() ScopeFrame {
	p.histMu.Lock()
	defer p.histMu.Unlock()
	return p.hist.Clone()
}

func (p *Player) clearHistory() {
	p.histMu.Lock()
	p.hist = ScopeFrame{}
	p.histMu.Unlock()
}

// pushHistory appends the blocks of a frame to the history and drops what is
// older than ScopeHistoryMs.
func (p *Player) pushHistory(f ScopeFrame) {
	keep := p.eng.SampleRate() * ScopeHistoryMs / 1000
	p.histMu.Lock()
	defer p.histMu.Unlock()
	if len(p.hist.SIDs) != len(f.SIDs) {
		p.hist.SIDs = make([][3][]int16, len(f.SIDs))
	}
	p.hist.Frame = f.Frame
	for i := range f.SIDs {
		if len(f.SIDs[i][0]) == 0 {
			// This chip has no scope: what was kept of it is old.
			p.hist.SIDs[i] = [3][]int16{}
			continue
		}
		for v := 0; v < 3; v++ {
			h := append(p.hist.SIDs[i][v], f.SIDs[i][v]...)
			if len(h) > keep {
				h = append(h[:0], h[len(h)-keep:]...)
			}
			p.hist.SIDs[i][v] = h
		}
	}
}

// ScopeAll asks SetScope for every SID of the tune.
const ScopeAll uint16 = 1<<MaxSIDs - 1

// SetScope turns the per-voice oscilloscope on for the SIDs in mask (bit i is
// chip i; ScopeAll is all of them) and off for the others; 0 turns it off.
// While it is on, every frame the player runs leaves blocks of samples per
// voice (see Scope) at a small cost; while it
// is off the player does no work for it. A failure to attach is reported by
// ScopeErr (the player keeps playing without a scope).
func (p *Player) SetScope(mask uint16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.scopeMask.Store(uint32(mask))
	if p.State() != Playing {
		p.applyScope() // no worker runs: the engine is ours
	}
}

// ScopeErr returns the error of the last attempt to attach the scope, nil if
// it worked or none was made.
func (p *Player) ScopeErr() error {
	if e := p.scopeErr.Load(); e != nil {
		return *e
	}
	return nil
}

// Scope returns the oscilloscope blocks of the newest frame played, or an
// empty frame while the scope is off. The blocks are a copy: the caller may
// keep and change them. The frame leads the speakers by the delay of the
// output buffers (20 to 40 ms); Frame says which frame it is.
func (p *Player) Scope() ScopeFrame {
	if f := p.scope.Load(); f != nil {
		return f.Clone()
	}
	return ScopeFrame{}
}

// applyScope makes the engine's scope follow the request; only the goroutine
// that owns the engine calls it.
func (p *Player) applyScope() {
	want := uint16(p.scopeMask.Load())
	if want == 0 {
		if p.eng.ScopeAttached() {
			p.eng.DetachScope()
			p.scope.Store(nil)
			p.clearHistory()
		}
		return
	}
	// The engine ignores bits of SIDs the tune does not have.
	if p.eng.ScopeMask() == want&(1<<p.eng.SIDCount()-1) {
		return
	}
	if err := p.eng.SetScope(want); err != nil {
		p.scopeMask.Store(0)
		p.scopeErr.Store(&err)
		return
	}
	p.scopeErr.Store(nil)
}

// SetPan places chip 0..MaxSIDs-1 of a stereo player (see Engine.SetPan); PanDefault
// goes back to the default. It is heard from the next frame.
func (p *Player) SetPan(sid int, pan Pan) error {
	if sid < 0 || sid >= MaxSIDs || pan > PanRight {
		return fmt.Errorf("sid: no chip %d or pan %d", sid, pan)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pan[sid].Store(uint32(pan))
	if p.State() != Playing {
		p.applyPan()
	}
	return nil
}

// SetFoldDown mixes every chip into both channels (the mono fold-down of a
// stereo player); it is heard from the next frame.
func (p *Player) SetFoldDown(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fold.Store(on)
	if p.State() != Playing {
		p.applyPan()
	}
}

// applyPan copies the stereo requests to the engine; only the goroutine that
// owns the engine calls it.
func (p *Player) applyPan() {
	for i := range p.pan {
		_ = p.eng.SetPan(i, Pan(p.pan[i].Load()))
	}
	p.eng.SetFoldDown(p.fold.Load())
}

// WriteSID writes a register of chip sid as the tune's own code would, at the
// start of the next frame (while the player plays) or at once (while it does
// not). It is for tools that play a chip by hand, such as the SID keyboard; a
// tune that writes the same register overwrites the value. reg is 0..31.
func (p *Player) WriteSID(sid int, reg, v byte) error {
	return p.WriteSIDAfter(sid, reg, v, 0, 0)
}

// WriteSIDAfter is WriteSID that waits frames whole frames after the write
// that was queued before it is applied, so a gate that goes off and on again
// gives the envelope a frame to restart in. A write with the same tag can be
// taken back by CancelWrites. While the player does not play, every write is
// applied at once.
func (p *Player) WriteSIDAfter(sid int, reg, v byte, frames, tag int) error {
	return p.WriteSIDs([]RegWrite{{SID: sid, Reg: reg, Val: v, Frames: frames, Tag: tag}})
}

// RegWrite is one register write for WriteSIDs.
type RegWrite struct {
	SID      int
	Reg, Val byte
	// Frames and Tag are those of WriteSIDAfter.
	Frames, Tag int
}

// WriteSIDs queues several writes as one: the goroutine that plays sees all of
// them at the same time, so the writes that are due go to the chip between the
// same two frames and the delayed ones are due in the same later frame. A note
// written register by register with WriteSIDAfter can be split over two
// frames, and the frame between them sounds a half-written voice. Nothing is
// queued when a write is out of range or the queue is full.
func (p *Player) WriteSIDs(ws []RegWrite) error {
	for _, w := range ws {
		if w.SID < 0 || w.SID >= p.eng.SIDCount() || w.Reg > 31 || w.Frames < 0 || w.Frames > 100 {
			return fmt.Errorf("sid: no register %d of chip %d", w.Reg, w.SID)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.wrMu.Lock()
	if len(ws) > maxPendingWrites-len(p.wr) {
		p.wrMu.Unlock()
		return errors.New("sid: too many register writes waiting")
	}
	for _, w := range ws {
		p.wr = append(p.wr, sidWrite{sid: w.SID, reg: w.Reg, val: w.Val, delay: w.Frames, tag: w.Tag})
	}
	p.wrMu.Unlock()
	if p.State() != Playing {
		p.applyWrites(true) // no worker runs: the engine is ours
	}
	return nil
}

// CancelWrites drops the writes of a tag that are still waiting.
func (p *Player) CancelWrites(tag int) {
	p.wrMu.Lock()
	defer p.wrMu.Unlock()
	keep := p.wr[:0]
	for _, w := range p.wr {
		if w.tag != tag || tag == 0 {
			keep = append(keep, w)
		}
	}
	p.wr = keep
}

type sidWrite struct {
	sid      int
	reg, val byte
	delay    int   // frames to wait from the first look at it
	tag      int   // for CancelWrites; 0 is none
	seen     bool  // the goroutine has looked at it
	due      int64 // the frame count it is applied at, once seen
}

// applyWrites hands the queued register writes that are due to the engine, in
// order; only the goroutine that owns the engine calls it. A write with a delay
// is due that many frames after the first time it is looked at, which is the
// moment the writes before it are applied. all applies everything (the player
// is not running).
func (p *Player) applyWrites(all bool) {
	p.wrMu.Lock()
	var due, keep []sidWrite
	for _, w := range p.wr {
		if w.delay > 0 && !w.seen {
			w.seen, w.due = true, p.runs+int64(w.delay)
		}
		if all || w.delay == 0 || p.runs >= w.due {
			due = append(due, w)
		} else {
			keep = append(keep, w)
		}
	}
	p.wr = keep
	p.wrMu.Unlock()
	for _, x := range due {
		p.eng.WriteSID(x.sid, x.reg, x.val)
	}
}

// applyMutes copies the mute bits to the engine; only the goroutine that owns
// the engine calls it.
func (p *Player) applyMutes() {
	for s := 0; s < MaxSIDs; s++ {
		bits := p.mute[s].Load()
		for v := 0; v < 3; v++ {
			if on := bits>>v&1 != 0; on != p.eng.VoiceMuted(s, v) {
				p.eng.SetVoiceMute(s, v, on)
			}
		}
	}
}

// Seek moves to a time in the song by running it from the start without
// sound, so a late position takes as long as it takes to emulate.
func (p *Player) Seek(to time.Duration) error {
	if to < 0 {
		return fmt.Errorf("%w: negative", ErrPosition)
	}
	f := p.frameOf(to)
	if f > MaxFrames {
		return fmt.Errorf("%w: too far", ErrPosition)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.State() == Playing {
		p.seek.Store(f + 1)
		return nil
	}
	if p.eng.Song() == 0 {
		return ErrNotStarted
	}
	if err := p.eng.SeekFrame(int(f)); err != nil {
		return err
	}
	p.frame.Store(f)
	return nil
}

// SetLoop makes playback jump from the end of the fragment back to its start.
// The jump re-runs the song silently to the start, so a fragment that starts
// late in the song makes a pause at each loop.
func (p *Player) SetLoop(from, to time.Duration) error {
	if from < 0 || to <= from {
		return fmt.Errorf("%w: a loop needs 0 <= from < to", ErrBadLoop)
	}
	f, t := p.frameOf(from), p.frameOf(to)
	if t <= f || t > MaxFrames {
		return fmt.Errorf("%w: the loop is shorter than a frame or too far", ErrBadLoop)
	}
	p.loopAt.Store(f)
	p.loopTo.Store(t)
	return nil
}

// ClearLoop turns the loop off.
func (p *Player) ClearLoop() { p.loopTo.Store(0) }

func (p *Player) startWorker() {
	p.stop = make(chan struct{})
	p.done = make(chan struct{})
	p.state.Store(int32(Playing))
	go p.run(p.stop, p.done)
}

func (p *Player) stopWorker() {
	if p.stop == nil {
		return
	}
	close(p.stop)
	<-p.done
	p.stop, p.done = nil, nil
}

func (p *Player) fail(err error) {
	p.setErr(err)
	p.out.Stop()
	p.state.Store(int32(Stopped))
}

// run is the goroutine: keep the output about target samples ahead.
func (p *Player) run(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	var pend []int16
	started := false
	for {
		select {
		case <-stop:
			return
		default:
		}
		p.applyMutes()
		p.applyPan()
		p.applyScope()
		p.applyWrites(false)
		if f := p.seek.Swap(0); f > 0 {
			if err := p.eng.SeekFrame(int(f - 1)); err != nil {
				p.fail(err)
				return
			}
			p.frame.Store(f - 1)
			p.out.Clear()
			pend = pend[:0]
		}
		if len(pend) > 0 {
			pend = pend[p.out.Write(pend):]
		}
		if len(pend) == 0 && p.out.Buffered() < p.target {
			samples, err := p.eng.RunFrame()
			if err != nil {
				p.fail(err)
				return
			}
			p.wrMu.Lock()
			p.runs++
			p.wrMu.Unlock()
			pend = append(pend[:0], samples...)
			s := p.eng.Snapshot()
			p.snap.Store(&s)
			if p.eng.ScopeAttached() {
				f := p.eng.Scope().Clone()
				p.scope.Store(&f)
				p.pushHistory(f)
			}
			p.frame.Store(int64(p.eng.Frame()))
			if to := p.loopTo.Load(); to > 0 && int64(p.eng.Frame()) >= to {
				if err := p.eng.SeekFrame(int(p.loopAt.Load())); err != nil {
					p.fail(err)
					return
				}
				p.frame.Store(int64(p.eng.Frame()))
			}
			continue
		}
		if !started && p.out.Buffered() >= p.target {
			if err := p.out.Start(); err != nil {
				p.fail(err)
				return
			}
			started = true
		}
		time.Sleep(2 * time.Millisecond)
	}
}
