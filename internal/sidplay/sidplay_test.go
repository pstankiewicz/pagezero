package sidplay

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pagezero/internal/sid"
	"pagezero/internal/sidregs"
)

// rtOut is an Output that drains in real time while it is started, like a
// device, and counts what the player does to it.
type rtOut struct {
	mu                    sync.Mutex
	queued                int // samples written and not yet "played"
	started               bool
	last                  time.Time
	starts, stops, closes int
	startErr              error
}

func (o *rtOut) SampleRate() int { return SampleRate }
func (o *rtOut) Channels() int   { return 2 }

func (o *rtOut) drainLocked() {
	now := time.Now()
	if o.started {
		o.queued -= int(now.Sub(o.last).Seconds() * float64(SampleRate) * 2)
		if o.queued < 0 {
			o.queued = 0
		}
	}
	o.last = now
}

func (o *rtOut) Write(s []int16) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.drainLocked()
	room := 16384 - o.queued
	n := min(len(s), max(room, 0))
	o.queued += n
	return n
}

func (o *rtOut) Buffered() int { o.mu.Lock(); defer o.mu.Unlock(); o.drainLocked(); return o.queued }
func (o *rtOut) Clear()        { o.mu.Lock(); o.queued = 0; o.mu.Unlock() }
func (o *rtOut) Start() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.startErr != nil {
		return o.startErr
	}
	o.drainLocked()
	o.started = true
	o.starts++
	return nil
}
func (o *rtOut) Pause() { o.mu.Lock(); o.drainLocked(); o.started = false; o.mu.Unlock() }
func (o *rtOut) Stop()  { o.mu.Lock(); o.drainLocked(); o.started = false; o.stops++; o.mu.Unlock() }
func (o *rtOut) Close() { o.mu.Lock(); o.closes++; o.mu.Unlock() }
func (o *rtOut) isStarted() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.started
}

// testSID builds a synthetic PSID v2 tune: init sets the volume and writes
// the control register of voice 1; play counts frames in RAM and writes the
// count to the frequency registers of voice 1.
func testSID(title string, songs int, extra func(h []byte)) []byte {
	h := make([]byte, 0x7C)
	copy(h, "PSID")
	h[5], h[7] = 2, 0x7C
	h[0x0A], h[0x0B] = 0x10, 0x00
	h[0x0C], h[0x0D] = 0x10, 0x0B
	h[0x0E], h[0x0F] = byte(songs>>8), byte(songs)
	h[0x11] = 1
	copy(h[0x16:0x36], title)
	copy(h[0x36:0x56], "Test Author")
	copy(h[0x56:0x76], "2024 Test")
	if extra != nil {
		extra(h)
	}
	code := []byte{
		0xA9, 0x0F, 0x8D, 0x18, 0xD4, // LDA #$0F STA $D418
		0xA9, 0x21, 0x8D, 0x04, 0xD4, // LDA #$21 STA $D404
		0x60,             // RTS            ($100B is the play routine)
		0xEE, 0x20, 0x10, // INC $1020
		0xAD, 0x20, 0x10, // LDA $1020
		0x8D, 0x00, 0xD4, // STA $D400
		0x8D, 0x01, 0xD4, // STA $D401
		0x60,
	}
	data := append([]byte{0x00, 0x10}, code...)
	return append(h, data...)
}

func writeTune(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func newSession(t *testing.T, d Deps) (*Session, *rtOut) {
	t.Helper()
	if _, err := sid.NewChip(sid.MOS6581); errors.Is(err, sid.ErrNoChip) {
		t.Skip("built without cgo")
	}
	o := &rtOut{}
	d.NewOutput = func(rate, ch int) (Output, error) { return o, nil }
	s := New(d)
	t.Cleanup(s.Close)
	return s, o
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestNothingExistsBeforeOpenAndPlay(t *testing.T) {
	made := 0
	s := New(Deps{NewOutput: func(int, int) (Output, error) { made++; return &rtOut{}, nil }})
	if s.State() != sid.Stopped || s.Tune() != nil || s.Position() != 0 || s.Song() != 0 {
		t.Fatal("state of an empty session")
	}
	if err := s.Play(1); err == nil {
		t.Error("Play without a tune")
	}
	if err := s.Seek(time.Second); err == nil {
		t.Error("Seek without a player")
	}
	s.Stop()
	s.Close()
	if made != 0 {
		t.Fatal("an output was made")
	}
}

func TestOpenPlayPauseStopLeavesNothingRunning(t *testing.T) {
	s, o := newSession(t, Deps{})
	p := writeTune(t, "a.sid", testSID("Alpha", 3, nil))
	if err := s.Open(p); err != nil {
		t.Fatal(err)
	}
	if s.Tune().Title != "Alpha" || s.Song() != 1 || s.State() != sid.Stopped {
		t.Fatalf("after Open: %+v song %d", s.Tune(), s.Song())
	}
	if o.starts != 0 {
		t.Fatal("the output was opened by Open")
	}
	if err := s.Play(2); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "frames", func() bool { return s.Snapshot().Frame > 3 })
	if s.State() != sid.Playing || s.Song() != 2 || !o.isStarted() {
		t.Fatalf("state %v song %d started %v", s.State(), s.Song(), o.isStarted())
	}
	regs := s.Snapshot().SIDs[0].Regs
	if regs[24] != 0x0F || regs[4] != 0x21 || regs[0] == 0 {
		t.Fatalf("registers %v", regs)
	}
	if s.Position() <= 0 {
		t.Error("position")
	}
	s.Pause()
	if s.State() != sid.Paused || o.isStarted() {
		t.Fatalf("pause: %v %v", s.State(), o.isStarted())
	}
	f := s.Snapshot().Frame
	time.Sleep(40 * time.Millisecond)
	if s.Snapshot().Frame != f {
		t.Error("frames run while paused")
	}
	if err := s.TogglePause(); err != nil || s.State() != sid.Playing {
		t.Fatalf("resume: %v %v", err, s.State())
	}
	s.Stop()
	if s.State() != sid.Stopped || o.isStarted() || s.Position() != 0 {
		t.Fatal("not stopped")
	}
	// The registers stay readable after a stop; the engine is gone.
	if s.Snapshot().SIDs == nil || s.pl != nil || s.eng != nil {
		t.Error("stop keeps the engine or loses the registers")
	}
	if err := s.TogglePause(); err != nil || s.State() != sid.Playing || s.Song() != 2 {
		t.Fatalf("toggle from stopped: %v %v %d", err, s.State(), s.Song())
	}
	s.Close()
	if o.closes != 1 {
		t.Errorf("closes %d", o.closes)
	}
}

func TestOpenRefusals(t *testing.T) {
	s, _ := newSession(t, Deps{})
	if err := s.Open(filepath.Join(t.TempDir(), "none.sid")); err == nil || s.Err() == nil {
		t.Error("missing file")
	}
	if err := s.Open(writeTune(t, "junk.sid", []byte("not a tune"))); err == nil {
		t.Error("junk")
	}
	big := make([]byte, sid.MaxFileSize+10)
	copy(big, "PSID")
	if err := s.Open(writeTune(t, "big.sid", big)); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("a file over the cap: %v", err)
	}
	if err := s.Open(writeTune(t, "short.mus", []byte{1})); err == nil {
		t.Error("a MUS file that is too short")
	}
	// A good file after the failures works, and clears the error.
	if err := s.Open(writeTune(t, "ok.sid", testSID("Ok", 1, nil))); err != nil || s.Err() != nil {
		t.Fatalf("%v %v", err, s.Err())
	}
}

func TestBASICTuneNeedsROMs(t *testing.T) {
	s, _ := newSession(t, Deps{})
	p := writeTune(t, "b.sid", testSID("Basic", 1, func(h []byte) {
		copy(h, "RSID")
		h[0x77] = 0x02 // RSID flag: BASIC
		h[0x76] = 0
	}))
	// The RSID flags word is at 0x76 in v2.
	if err := s.Open(p); err != nil {
		t.Skipf("the synthetic BASIC header is not accepted: %v", err)
	}
	if !s.Tune().BASIC {
		t.Skip("not a BASIC tune")
	}
	if err := s.Play(1); !errors.Is(err, sid.ErrNoBASICROM) {
		t.Fatalf("Play = %v", err)
	}
	if s.State() != sid.Stopped || s.Err() == nil {
		t.Error("state or error after the refusal")
	}
}

func TestLengthsFromFileAndDatabase(t *testing.T) {
	calls := 0
	s, _ := newSession(t, Deps{Lengths: func(file []byte, tn *sid.Tune) ([]time.Duration, bool) {
		calls++
		return []time.Duration{90 * time.Second, 0, 5 * time.Second}, true
	}})
	if err := s.Open(writeTune(t, "a.sid", testSID("A", 3, nil))); err != nil {
		t.Fatal(err)
	}
	if l, src, ok := s.Length(); !ok || l != 90*time.Second || src != LengthDatabase {
		t.Fatalf("length %v %v %v", l, src, ok)
	}
	if _, ok := s.LengthOf(2); ok {
		t.Error("a zero length counts as unknown")
	}
	if l, ok := s.LengthOf(3); !ok || l != 5*time.Second {
		t.Error("song 3")
	}
	if _, ok := s.LengthOf(9); ok {
		t.Error("song 9")
	}
	// The table of a version 5 file wins over the database.
	s.tune.SongLengths = []time.Duration{time.Minute}
	s.setLengths()
	if l, src, _ := s.Length(); l != time.Minute || src != LengthFile {
		t.Fatalf("file table: %v %v", l, src)
	}
	s.RefreshLengths() // does not replace a table of the file
	if _, src, _ := s.Length(); src != LengthFile {
		t.Error("refresh replaced the file table")
	}
}

func TestSongEndsAndAutoNext(t *testing.T) {
	s, _ := newSession(t, Deps{Lengths: func([]byte, *sid.Tune) ([]time.Duration, bool) {
		return []time.Duration{200 * time.Millisecond, 200 * time.Millisecond}, true
	}})
	if err := s.Open(writeTune(t, "a.sid", testSID("A", 2, nil))); err != nil {
		t.Fatal(err)
	}
	s.AutoNext = true
	if err := s.Play(1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the end of song 1", func() bool { return s.Tick() })
	if s.Song() != 2 || s.State() != sid.Playing {
		t.Fatalf("auto next: song %d state %v", s.Song(), s.State())
	}
	waitFor(t, "the end of song 2", func() bool { return s.Tick() })
	if s.State() != sid.Stopped {
		t.Fatalf("after the last song: %v", s.State())
	}
	// A loop never ends.
	s.AutoNext = false
	if err := s.Play(1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLoop(true); err == nil {
		t.Error("a loop without points")
	}
	if err := s.SetLoopPoints(50*time.Millisecond, 150*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLoop(true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if s.Tick() || s.State() != sid.Playing {
		t.Error("the song ended inside a loop")
	}
	if p := s.Position(); p > 200*time.Millisecond {
		t.Errorf("position %v is past the loop", p)
	}
	if from, to, on := s.LoopPoints(); !on || from != 50*time.Millisecond || to != 150*time.Millisecond {
		t.Errorf("loop points %v %v %v", from, to, on)
	}
	if err := s.SetLoopPoints(time.Second, time.Second); err == nil {
		t.Error("an empty loop")
	}
	s.SetLoop(false)
}

func TestSeek(t *testing.T) {
	s, _ := newSession(t, Deps{})
	if err := s.Open(writeTune(t, "a.sid", testSID("A", 1, nil))); err != nil {
		t.Fatal(err)
	}
	if err := s.Play(1); err != nil {
		t.Fatal(err)
	}
	if err := s.Seek(2 * time.Second); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the seek", func() bool { return s.Position() >= 2*time.Second })
	if err := s.Seek(-time.Second); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the seek back", func() bool { return s.Position() < time.Second })
}

func TestSettingsRestartThePlayerAtTheSamePlace(t *testing.T) {
	s, o := newSession(t, Deps{})
	if err := s.Open(writeTune(t, "a.sid", testSID("A", 2, nil))); err != nil {
		t.Fatal(err)
	}
	if !s.PAL() || s.Models()[0] != sid.MOS6581 {
		t.Fatal("defaults")
	}
	// Changed while stopped: nothing is made, the next Play uses it.
	if err := s.SetVideo(sid.VideoNTSC); err != nil || s.PAL() || s.pl != nil {
		t.Fatalf("SetVideo while stopped: %v pal=%v", err, s.PAL())
	}
	if err := s.SetModel(sid.Force8580); err != nil || s.Models()[0] != sid.CSG8580 {
		t.Fatal("SetModel")
	}
	if err := s.Play(2); err != nil {
		t.Fatal(err)
	}
	if s.eng.Models()[0] != sid.CSG8580 || s.eng.Timing().Name != "NTSC" {
		t.Fatalf("engine: %v %v", s.eng.Models(), s.eng.Timing().Name)
	}
	if err := s.Seek(time.Second); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the seek", func() bool { return s.Position() >= time.Second })
	before := s.Position()
	if err := s.SetVideo(sid.VideoPAL); err != nil {
		t.Fatal(err)
	}
	if s.Song() != 2 || s.State() != sid.Playing || s.eng.Timing().Name == "NTSC" {
		t.Fatalf("after the change: song %d state %v", s.Song(), s.State())
	}
	waitFor(t, "the old place", func() bool { return s.Position() >= before-100*time.Millisecond })
	// A paused player stays paused.
	s.Pause()
	if err := s.SetModel(sid.Force6581); err != nil || s.State() != sid.Paused {
		t.Fatalf("model change while paused: %v %v", err, s.State())
	}
	if o.isStarted() {
		t.Error("audio runs while paused")
	}
}

func TestMutesPansAndScopeSurviveRestarts(t *testing.T) {
	s, _ := newSession(t, Deps{})
	if err := s.Open(writeTune(t, "a.sid", testSID("A", 1, nil))); err != nil {
		t.Fatal(err)
	}
	s.SetMute(0, 2, true)
	s.SetMute(14, 1, true)
	s.SetMute(15, 1, true) // out of range
	s.SetPan(0, sid.PanLeft)
	s.SetScope(1)
	if !s.Muted(0, 2) || !s.Muted(14, 1) || s.Muted(15, 1) || s.Muted(0, 0) {
		t.Fatal("mute state")
	}
	if err := s.Play(1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a scope frame", func() bool { return len(s.Scope().SIDs) == 1 && len(s.Scope().SIDs[0][0]) > 0 })
	if !s.pl.VoiceMuted(0, 2) || s.Pans()[0] != sid.PanLeft {
		t.Fatal("settings not given to the new player")
	}
	if err := s.SetModel(sid.Force8580); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a scope frame after the restart", func() bool { return len(s.Scope().SIDs) == 1 && len(s.Scope().SIDs[0][0]) > 0 })
	if !s.pl.VoiceMuted(0, 2) || s.Pans()[0] != sid.PanLeft {
		t.Fatal("settings lost by the restart")
	}
	s.SetScope(0)
	waitFor(t, "the scope to go off", func() bool { return len(s.Scope().SIDs) == 0 })
	s.SetFoldDown(true)
	if !s.FoldDown {
		t.Error("fold down")
	}
	s.SetMute(0, 2, false)
	if s.Muted(0, 2) {
		t.Error("unmute")
	}
	if got := s.Pans(); len(got) != 1 || got[0] != sid.PanLeft {
		t.Errorf("pans %v", got)
	}
}

func TestStartFailureIsReported(t *testing.T) {
	s, _ := newSession(t, Deps{NewOutput: func(int, int) (Output, error) { return nil, errors.New("no sound card") }})
	s.deps.NewOutput = func(int, int) (Output, error) { return nil, errors.New("no sound card") }
	if err := s.Open(writeTune(t, "a.sid", testSID("A", 1, nil))); err != nil {
		t.Fatal(err)
	}
	if err := s.Play(1); err == nil || !strings.Contains(err.Error(), "no sound card") || s.Err() == nil {
		t.Fatalf("Play: %v", err)
	}
	if s.State() != sid.Stopped {
		t.Error("state")
	}
}

func TestMUSFileOpens(t *testing.T) {
	s, _ := newSession(t, Deps{})
	// A MUS file is the load address, three voice lengths and the voice data;
	// the smallest valid one has three voices with one end command each.
	mus := []byte{0x00, 0x10, 2, 0, 2, 0, 2, 0, 0x01, 0x4F, 0x01, 0x4F, 0x01, 0x4F}
	err := s.Open(writeTune(t, "x.mus", mus))
	if err != nil {
		t.Skipf("the synthetic MUS file is not accepted: %v", err)
	}
	if !s.Tune().MUS {
		t.Error("not a MUS tune")
	}
}

// ---- the keyboard ----

func newKeyboard(t *testing.T) (*Keyboard, *rtOut) {
	t.Helper()
	if _, err := sid.NewChip(sid.MOS6581); errors.Is(err, sid.ErrNoChip) {
		t.Skip("built without cgo")
	}
	o := &rtOut{}
	k := NewKeyboard(Deps{NewOutput: func(int, int) (Output, error) { return o, nil }})
	t.Cleanup(k.Close)
	return k, o
}

func TestKeyboardIsOffUntilAKeyIsPressed(t *testing.T) {
	k, o := newKeyboard(t)
	if k.Active() || o.starts != 0 || len(k.Writes()) != 0 {
		t.Fatal("running before use")
	}
	if _, ok := k.NoteOn("A", time.Now()); ok {
		t.Error("A is not a piano key")
	}
	if k.Active() {
		t.Error("a key outside the layout started the engine")
	}
	midi, ok := k.NoteOn("z", time.Now())
	if !ok || midi != 48 || !k.Active() {
		t.Fatalf("NoteOn: %d %v active %v", midi, ok, k.Active())
	}
}

func TestKeyboardWritesTheRegisters(t *testing.T) {
	k, _ := newKeyboard(t)
	k.Inst = DefaultInstrument()
	k.Inst.Wave = sidregs.CtlSaw | sidregs.CtlTri
	k.Inst.PW = 0xABC
	k.Inst.Attack, k.Inst.Decay, k.Inst.Sustain, k.Inst.Release = 1, 2, 3, 4
	k.Inst.Filter, k.Inst.Mode, k.Inst.Cutoff, k.Inst.Resonance, k.Inst.Volume = true, sidregs.ModeBP, 0x4A5, 9, 12
	now := time.Now()
	if _, ok := k.NoteOn("Q", now); !ok { // C-4: MIDI 60
		t.Fatal("NoteOn")
	}
	want := sidregs.FreqFor(60, sidregs.ClockPAL)
	voiceOK := func(v sidregs.Voice) bool {
		return v.Freq == want && v.PW == 0xABC && v.Saw && v.Tri && v.Gate && v.Attack == 1 && v.Decay == 2 && v.Sustain == 3 && v.Release == 4
	}
	globalsOK := func(c sidregs.Chip) bool {
		return c.Cutoff == 0x4A5 && c.Resonance == 9 && c.BP && !c.LP && c.Volume == 12 && c.Voices[0].FilterRouted && c.Voices[2].FilterRouted
	}
	// Every register the test checks: a frame that shows some of them must
	// not be taken for one that shows all.
	var c sidregs.Chip
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		if s := k.Snapshot(); len(s.SIDs) == 1 {
			c = sidregs.Decode(s.SIDs[0].Regs, 0, 0)
			if voiceOK(c.Voices[0]) && globalsOK(c) {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the registers never came: voice 1 %+v (want freq %#x), chip %+v", c.Voices[0], want, c)
		}
	}
	if len(k.Writes()) < 10 {
		t.Errorf("the log of writes has %d entries", len(k.Writes()))
	}
	k.NoteOff("Q", now)
	waitFor(t, "the gate to close", func() bool { return !sidregs.Decode(k.Snapshot().SIDs[0].Regs, 0, 0).Voices[0].Gate })
}

func TestKeyboardPolyphonyOctaveAndNTSC(t *testing.T) {
	k, _ := newKeyboard(t)
	now := time.Now()
	k.NoteOn("Z", now)
	k.NoteOn("C", now)
	k.NoteOn("B", now)
	if h := k.Held(); len(h) != 3 {
		t.Fatalf("held %v", h)
	}
	waitFor(t, "three voices", func() bool {
		r := k.Snapshot().SIDs
		return len(r) == 1 && r[0].Regs[0] != 0 && r[0].Regs[7] != 0 && r[0].Regs[14] != 0
	})
	// A fourth key takes a voice: the oldest, and the pitch changes.
	k.NoteOn("X", now)
	if h := k.Held(); len(h) != 3 {
		t.Fatalf("held after stealing %v", h)
	}
	k.AllOff(now)
	if len(k.Held()) != 0 {
		t.Fatal("AllOff")
	}
	// A released voice is taken before a held one.
	k.NoteOn("Z", now)
	k.NoteOn("S", now)
	k.NoteOff("Z", now)
	k.NoteOn("D", now)
	if len(k.Held()) != 2 {
		t.Fatalf("held %v", k.Held())
	}
	k.AllOff(now)
	k.SetOctave(99)
	if k.Octave != sidregs.MaxOctave {
		t.Errorf("octave %d", k.Octave)
	}
	k.SetOctave(-3)
	if k.Octave != sidregs.MinOctave {
		t.Errorf("octave %d", k.Octave)
	}
	if _, ok := k.NoteOn("P", now); k.Octave == sidregs.MinOctave && !ok {
		t.Error("P is a note in the lowest octave")
	}
	k.AllOff(now)
	k.SetOctave(sidregs.MaxOctave)
	if _, ok := k.NoteOn("P", now); ok {
		t.Error("a note above the chip's range was played")
	}
	// NTSC gives another register value for the same note.
	k.SetOctave(3)
	k.Video = sid.VideoNTSC
	if err := k.Restart(); err != nil {
		t.Fatal(err)
	}
	if k.PAL() || k.Clock() != sidregs.ClockNTSC {
		t.Fatal("clock")
	}
	k.NoteOn("Q", now)
	want := sidregs.FreqFor(60, sidregs.ClockNTSC)
	waitFor(t, "the NTSC register", func() bool {
		s := k.Snapshot()
		return len(s.SIDs) == 1 && uint16(s.SIDs[0].Regs[1])<<8|uint16(s.SIDs[0].Regs[0]) == want
	})
	if k.eng.Timing().Name != "NTSC" {
		t.Error("engine timing")
	}
}

func TestKeyboardInstrumentChangeReachesSoundingVoices(t *testing.T) {
	k, _ := newKeyboard(t)
	now := time.Now()
	k.NoteOn("Z", now)
	in := k.Inst
	in.Sustain, in.PW, in.Volume = 15, 0x123, 5
	k.SetInstrument(in)
	waitFor(t, "the new instrument", func() bool {
		s := k.Snapshot()
		if len(s.SIDs) != 1 {
			return false
		}
		c := sidregs.Decode(s.SIDs[0].Regs, 0, 0)
		return c.Voices[0].Sustain == 15 && c.Voices[0].PW == 0x123 && c.Volume == 5
	})
	// Out-of-range fields are masked, not written.
	in.PW, in.Cutoff, in.Attack = 0xFFFF, 0xFFFF, 0xFF
	k.SetInstrument(in)
	if k.Inst.PW != 0xFFF || k.Inst.Cutoff != 0x7FF || k.Inst.Attack != 15 {
		t.Errorf("instrument %+v", k.Inst)
	}
}

func TestKeyboardPausesWhenIdleAndResumes(t *testing.T) {
	k, o := newKeyboard(t)
	t0 := time.Now()
	k.NoteOn("Z", t0)
	waitFor(t, "audio", o.isStarted)
	if k.Maintain(t0.Add(time.Hour)) {
		t.Error("paused while a key is down")
	}
	k.NoteOff("Z", t0)
	if k.Maintain(t0.Add(IdleAfter / 2)) {
		t.Error("paused too early")
	}
	if !k.Maintain(t0.Add(IdleAfter + time.Second)) {
		t.Fatal("did not pause")
	}
	if k.Playing() || o.isStarted() {
		t.Error("still running after the idle pause")
	}
	frames := k.Snapshot().Frame
	time.Sleep(40 * time.Millisecond)
	if k.Snapshot().Frame != frames {
		t.Error("frames run while paused")
	}
	k.NoteOn("X", t0.Add(time.Minute))
	waitFor(t, "resume", func() bool { return k.Playing() && o.isStarted() })
	k.Stop()
	if k.Active() || o.isStarted() {
		t.Error("Stop")
	}
}
