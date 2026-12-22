package sid

import (
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"pagezero/internal/audio"
)

// fakeOut is an Output the test drains by hand.
type fakeOut struct {
	mu       sync.Mutex
	rate     int
	channels int
	capacity int
	buf      []int16
	total    int // samples ever written
	started  bool
	starts   int
	pauses   int
	stops    int
	startErr error
}

func newFakeOut() *fakeOut { return &fakeOut{rate: DefaultSampleRate, channels: 1, capacity: 8192} }

func (o *fakeOut) SampleRate() int { return o.rate }
func (o *fakeOut) Channels() int   { return o.channels }
func (o *fakeOut) Write(s []int16) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := o.capacity - len(o.buf)
	if n > len(s) {
		n = len(s)
	}
	o.buf = append(o.buf, s[:n]...)
	o.total += n
	return n
}
func (o *fakeOut) Buffered() int { o.mu.Lock(); defer o.mu.Unlock(); return len(o.buf) }
func (o *fakeOut) Clear()        { o.mu.Lock(); o.buf = o.buf[:0]; o.mu.Unlock() }
func (o *fakeOut) Start() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.startErr != nil {
		return o.startErr
	}
	o.started = true
	o.starts++
	return nil
}
func (o *fakeOut) Pause() { o.mu.Lock(); o.started = false; o.pauses++; o.mu.Unlock() }
func (o *fakeOut) Stop()  { o.mu.Lock(); o.started = false; o.stops++; o.mu.Unlock() }

// drain plays the part of the device: it takes what is buffered whenever
// the output is started.
func (o *fakeOut) drain() {
	o.mu.Lock()
	if o.started {
		o.buf = o.buf[:0]
	}
	o.mu.Unlock()
}

func (o *fakeOut) isStarted() bool { o.mu.Lock(); defer o.mu.Unlock(); return o.started }

// waitFrames drains the output until the player has run n frames.
func waitFrames(t *testing.T, p *Player, o *fakeOut, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for p.frame.Load() < int64(n) {
		if time.Now().After(deadline) {
			t.Fatalf("timeout at frame %d waiting for %d (state %v, err %v)", p.frame.Load(), n, p.State(), p.Err())
		}
		if p.State() == Stopped && p.Err() != nil {
			t.Fatalf("player stopped: %v", p.Err())
		}
		o.drain()
		time.Sleep(time.Millisecond)
	}
}

func newTestPlayer(t *testing.T, f sidFile) (*Player, *fakeOut, *[]*fakeChip) {
	t.Helper()
	e, chips := newTestEngine(t, f, Config{})
	o := newFakeOut()
	p, err := NewPlayer(e, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Stop)
	return p, o, chips
}

func TestPlayerPlaysPausesResumesStops(t *testing.T) {
	p, o, _ := newTestPlayer(t, counterTune())
	if p.State() != Stopped {
		t.Fatal("state before Play")
	}
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	if p.State() != Playing {
		t.Fatal("not playing")
	}
	waitFrames(t, p, o, 20)
	if !o.isStarted() || o.starts != 1 {
		t.Errorf("output started=%v starts=%d", o.isStarted(), o.starts)
	}
	snap := p.Snapshot()
	if snap.Frame == 0 || len(snap.SIDs) != 1 || snap.SIDs[0].Regs[0] == 0 {
		t.Errorf("snapshot %+v", snap)
	}
	if p.Position() <= 0 {
		t.Error("position")
	}

	p.Pause()
	if p.State() != Paused || o.pauses != 1 || o.isStarted() {
		t.Fatalf("pause: state %v pauses %d started %v", p.State(), o.pauses, o.isStarted())
	}
	frame := int(p.frame.Load())
	time.Sleep(30 * time.Millisecond)
	if int(p.frame.Load()) != frame {
		t.Error("the engine ran while paused")
	}
	if err := p.Resume(); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, p, o, frame+5)
	if o.starts != 2 {
		t.Errorf("starts %d after resume", o.starts)
	}

	p.Stop()
	if p.State() != Stopped || o.stops < 1 || o.isStarted() {
		t.Fatalf("stop: state %v stops %d", p.State(), o.stops)
	}
	frame = p.eng.Frame()
	time.Sleep(30 * time.Millisecond)
	if int(p.frame.Load()) != frame {
		t.Error("the engine ran after Stop")
	}
	p.Stop() // twice is fine
	p.Pause()
	if p.Resume() != nil || p.State() != Stopped {
		t.Error("Resume or Pause on a stopped player")
	}
}

func TestPlayerKeepsTheBufferShort(t *testing.T) {
	p, o, _ := newTestPlayer(t, counterTune())
	p.Play(1)
	// Never drain: the player must stop making frames at about its target.
	time.Sleep(100 * time.Millisecond)
	if b := o.Buffered(); b > 2*p.target+1000 {
		t.Errorf("%d samples buffered with a target of %d", b, p.target)
	}
	if p.frame.Load() > 6 {
		t.Errorf("%d frames run into an undrained output", p.frame.Load())
	}
	p.Stop()
}

func TestPlayerAudioMatchesTheEngine(t *testing.T) {
	p, o, _ := newTestPlayer(t, counterTune())
	p.Play(1)
	waitFrames(t, p, o, 50)
	p.Stop()
	o.mu.Lock()
	total, frames := o.total, p.eng.Frame()
	o.mu.Unlock()
	// One frame of samples may still be waiting to be written.
	want := frames * 48000 * palFrame / 985248 / palFrame
	_ = want
	perFrame := 48000.0 * palFrame / 985248
	if float64(total) < perFrame*float64(frames-2) || float64(total) > perFrame*float64(frames)+2 {
		t.Errorf("%d samples written for %d frames (%.1f per frame)", total, frames, perFrame)
	}
}

func TestPlayerVoiceMute(t *testing.T) {
	p, o, chips := newTestPlayer(t, counterTune())
	p.SetVoiceMute(0, 2, true) // before Play
	p.Play(1)
	waitFrames(t, p, o, 3)
	if !(*chips)[0].mute[2] || !p.VoiceMuted(0, 2) {
		t.Error("mute set before Play was lost")
	}
	p.SetVoiceMute(0, 0, true) // while playing
	waitFrames(t, p, o, int(p.frame.Load())+3)
	if !(*chips)[0].mute[0] {
		t.Error("mute while playing not applied")
	}
	p.SetVoiceMute(0, 0, false)
	p.Pause()
	p.SetVoiceMute(0, 2, false) // while paused
	if (*chips)[0].mute[2] {
		t.Error("unmute while paused not applied")
	}
	p.SetVoiceMute(5, 0, true)
	p.Stop()
}

func TestPlayerLoopsAFragment(t *testing.T) {
	p, o, chips := newTestPlayer(t, counterTune())
	// 5 to 12 frames of 19656 cycles = 0.1 to 0.2433 s.
	fr := p.eng.FrameRate()
	if err := p.SetLoop(time.Duration(5/fr*1e9), time.Duration(12/fr*1e9)); err != nil {
		t.Fatal(err)
	}
	p.Play(1)
	maxFrame, wraps := 0, 0
	last := 0
	deadline := time.Now().Add(10 * time.Second)
	for wraps < 3 && time.Now().Before(deadline) {
		o.drain()
		f := int(p.frame.Load())
		_ = f
		fp := int(p.frame.Load())
		if fp > maxFrame {
			maxFrame = fp
		}
		if fp < last {
			wraps++
		}
		last = fp
		time.Sleep(200 * time.Microsecond)
	}
	p.Stop()
	if wraps < 3 {
		t.Fatalf("the loop wrapped %d times", wraps)
	}
	if maxFrame > 13 {
		t.Errorf("played to frame %d, the loop ends at 12", maxFrame)
	}
	// The counter of the tune never passes the loop end either.
	for _, w := range (*chips)[0].writesTo(0) {
		if w.Val > 13 {
			t.Fatalf("counter %d: the song ran past the loop", w.Val)
		}
	}
	p.ClearLoop()
	if p.SetLoop(time.Second, time.Second) == nil || p.SetLoop(-1, time.Second) == nil {
		t.Error("an empty loop was accepted")
	}
}

func TestPlayerSeek(t *testing.T) {
	p, o, _ := newTestPlayer(t, counterTune())
	if err := p.Seek(time.Second); err == nil {
		t.Error("Seek before Play")
	}
	p.Play(1)
	waitFrames(t, p, o, 3)
	if err := p.Seek(time.Duration(30 / p.eng.FrameRate() * 1e9)); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, p, o, 33)
	if s := p.Snapshot(); s.SIDs[0].Regs[0] < 29 {
		t.Errorf("register 0 is %d after a seek to frame 30", s.SIDs[0].Regs[0])
	}
	p.Pause()
	if err := p.Seek(0); err != nil || p.eng.Frame() != 0 {
		t.Errorf("seek while paused: %v frame %d", err, p.eng.Frame())
	}
	if p.Seek(-time.Second) == nil {
		t.Error("negative seek")
	}
	p.Stop()
}

func TestPlayerReportsAJam(t *testing.T) {
	p, o, _ := newTestPlayer(t, sidFile{load: 0x1000, init: 0x1000, play: 0x1001, data: []byte{0x02, 0x60}})
	p.Play(1)
	deadline := time.Now().Add(5 * time.Second)
	for p.State() != Stopped && time.Now().Before(deadline) {
		o.drain()
		time.Sleep(time.Millisecond)
	}
	var je *JamError
	if !errors.As(p.Err(), &je) {
		t.Fatalf("err %v", p.Err())
	}
	if o.stops == 0 {
		t.Error("the output was not stopped after the error")
	}
	// Play clears the error. The tune jams again in its first frame, and the
	// goroutine may already have reported that when Play returns: then it is
	// a new error, not the old one.
	old := p.Err()
	if err := p.Play(1); err != nil {
		t.Errorf("replay: %v", err)
	}
	if err := p.Err(); err == old {
		t.Errorf("replay: the old error %v is still there", err)
	}
	p.Stop()
}

func TestPlayerOutputStartFailure(t *testing.T) {
	p, o, _ := newTestPlayer(t, counterTune())
	o.startErr = errors.New("no sound card")
	p.Play(1)
	deadline := time.Now().Add(5 * time.Second)
	for p.State() != Stopped && time.Now().Before(deadline) {
		o.drain()
		time.Sleep(time.Millisecond)
	}
	if p.Err() == nil || p.State() != Stopped {
		t.Errorf("state %v err %v", p.State(), p.Err())
	}
}

func TestPlayerRejectsMismatchedOutput(t *testing.T) {
	e, _ := newTestEngine(t, counterTune(), Config{})
	o := newFakeOut()
	o.channels = 2
	if _, err := NewPlayer(e, o); err == nil {
		t.Error("stereo output accepted")
	}
	o = newFakeOut()
	o.rate = 44100
	if _, err := NewPlayer(e, o); err == nil {
		t.Error("rate mismatch accepted")
	}
	if _, err := NewPlayer(nil, newFakeOut()); err == nil {
		t.Error("nil engine accepted")
	}
	if err := (&Player{eng: e, out: newFakeOut()}).Play(99); !errors.Is(err, ErrNoSong) {
		t.Errorf("%v", err)
	}
}

// The Player and the real Device together on the null output: no hardware,
// real callback thread. Run with -race.
func TestPlayerWithTheNullDevice(t *testing.T) {
	if !audio.Available() {
		t.Skip("built without cgo")
	}
	dev, err := audio.New(audio.Config{Backend: audio.BackendNull})
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	e, _ := newTestEngine(t, counterTune(), Config{})
	p, err := NewPlayer(e, dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	// Wait on the frame counter, not on a fixed sleep: a loaded machine
	// slows the producer, and the test must not fail for that.
	start := time.Now()
	deadline := start.Add(20 * time.Second)
	for p.frame.Load() < 20 && time.Now().Before(deadline) && p.Err() == nil {
		time.Sleep(5 * time.Millisecond)
	}
	elapsed := time.Since(start)
	if p.Err() != nil {
		t.Fatalf("%v", p.Err())
	}
	f := int(p.frame.Load())
	if f < 20 {
		t.Fatalf("only %d frames in %v", f, elapsed)
	}
	// The player must not run ahead of the real clock (prefill allowed).
	if max := int(elapsed/(20*time.Millisecond)) + 12; f > max+10 {
		t.Errorf("%d frames in %v of real time, want at most about %d", f, elapsed, max)
	}
	// Underruns only count when the machine kept up: 20 frames are 400 ms of
	// audio, so a run that took over twice that was starved by the host.
	if elapsed < 800*time.Millisecond {
		if u := dev.Underruns(); u > 3 {
			t.Errorf("%d underruns in %v", u, elapsed)
		}
	} else {
		t.Logf("host loaded (%v for 20 frames): underrun check skipped, %d underruns", elapsed, dev.Underruns())
	}
	p.Pause()
	if dev.Running() {
		t.Error("device running after Pause")
	}
	p.Resume()
	time.Sleep(50 * time.Millisecond)
	p.Stop()
	if dev.Running() {
		t.Error("device running after Stop")
	}
}

// PAGEZERO_AUDIO_TESTS=1: one second of a synthetic tune through reSIDfp and
// the real output.
func TestRealAudioPlaysTheSynthTuneForOneSecond(t *testing.T) {
	if os.Getenv("PAGEZERO_AUDIO_TESTS") != "1" {
		t.Skip("set PAGEZERO_AUDIO_TESTS=1 to play one second on the default output")
	}
	if !Available() || !audio.Available() {
		t.Skip("built without cgo")
	}
	// A pulse voice at about 440 Hz, set up by init, plus a gate toggle in
	// play so the register writes keep coming.
	init := cat(
		lda(0x0F), sta(0xD418),
		lda(0x45), sta(0xD400), lda(0x1D), sta(0xD401),
		lda(0x00), sta(0xD402), lda(0x08), sta(0xD403),
		lda(0x00), sta(0xD405), lda(0xF0), sta(0xD406),
		lda(0x41), sta(0xD404),
		rts(),
	)
	play := uint16(0x1000 + len(init))
	tune := mustParse(t, sidFile{load: 0x1000, init: 0x1000, play: play, data: cat(init, rts())})
	e, err := NewEngine(tune, Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	dev, err := audio.New(audio.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	p, err := NewPlayer(e, dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	p.Stop()
	if p.Err() != nil {
		t.Fatal(p.Err())
	}
	if f := e.Frame(); f < 25 || f > 60 {
		t.Errorf("%d frames in one second", f)
	}
	t.Logf("frames %d, underruns %d", e.Frame(), dev.Underruns())
}
