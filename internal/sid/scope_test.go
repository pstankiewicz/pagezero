package sid

import (
	"errors"
	"math"
	"testing"
	"time"
)

// threeVoiceTune plays three different voices; the play routine sweeps the
// pulse width of voice 2 so there is always something new to write. mode is
// the value of $D418 and route the one of $D417 (which voices go through the
// filter).
func threeVoiceTuneRoute(mode, route byte) sidFile {
	init := cat(
		lda(mode), sta(0xD418),
		lda(route), sta(0xD417),
		lda(0x40), sta(0xD416), // cutoff
		// voice 1: saw, about 220 Hz
		lda(0xA2), sta(0xD400), lda(0x0E), sta(0xD401),
		lda(0x08), sta(0xD405), lda(0xF4), sta(0xD406),
		lda(0x21), sta(0xD404),
		// voice 2: pulse, about 330 Hz
		lda(0x67), sta(0xD407), lda(0x15), sta(0xD408),
		lda(0x00), sta(0xD409), lda(0x04), sta(0xD40A),
		lda(0x00), sta(0xD40C), lda(0xF0), sta(0xD40D),
		lda(0x41), sta(0xD40B),
		// voice 3: triangle, about 110 Hz
		lda(0xD1), sta(0xD40E), lda(0x07), sta(0xD40F),
		lda(0x00), sta(0xD413), lda(0xF0), sta(0xD414),
		lda(0x11), sta(0xD412),
		rts(),
	)
	play := uint16(0x1000 + len(init))
	code := cat(init, inc(0x1100), ldaAbs(0x1100), sta(0xD40A), rts())
	return sidFile{load: 0x1000, init: 0x1000, play: play, data: code}
}

func threeVoiceTune() sidFile { return threeVoiceTuneRoute(0x1F, 0x01) }

// threeVoiceTuneVol routes voice 1 through the filter, with the given $D418.
func threeVoiceTuneVol(mode byte) sidFile { return threeVoiceTuneRoute(mode, 0x01) }

func scopeEngine(t *testing.T, f sidFile, cfg Config) *Engine {
	t.Helper()
	e, err := NewEngine(mustParse(t, f), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

// While no scope is on the chips are not asked for it, and no chip is added
// when it is on.
func TestScopeCostsNothingWhileDetached(t *testing.T) {
	f := threeVoiceTune()
	f.version, f.second = 3, 0x42
	factory, chips := fakeFactory()
	e := scopeEngine(t, f, Config{NewChip: factory})
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	runFrames(t, e, 3)
	if len(*chips) != 2 {
		t.Fatalf("%d chips, want 2", len(*chips))
	}
	if e.ScopeAttached() || len(e.Scope().SIDs) != 0 {
		t.Error("a scope exists before AttachScope")
	}
	for i, c := range *chips {
		if c.scopeSets != 0 || c.scopeTakes != 0 || c.scopeOn {
			t.Errorf("chip %d was asked for scope data while detached: %+v", i, c)
		}
	}

	if err := e.AttachScope(); err != nil {
		t.Fatal(err)
	}
	if len(*chips) != 2 {
		t.Fatalf("attaching made chips: %d", len(*chips))
	}
	runFrames(t, e, 2)
	sc := e.Scope()
	if sc.Frame != 5 || len(sc.SIDs) != 2 {
		t.Fatalf("scope frame %d with %d SIDs", sc.Frame, len(sc.SIDs))
	}
	for i, sid := range sc.SIDs {
		for v, blk := range sid {
			if n := len(blk); n < 900 || n > 1000 {
				t.Errorf("SID %d voice %d: %d samples in a frame, want about 960", i, v, n)
			}
			if blk[10] != int16(100*(v+1)) {
				t.Errorf("SID %d voice %d: sample %d", i, v, blk[10])
			}
		}
	}
	// A second attach changes nothing.
	sets := (*chips)[0].scopeSets
	if err := e.AttachScope(); err != nil || (*chips)[0].scopeSets != sets {
		t.Errorf("a second attach called the chip again (%d to %d): %v", sets, (*chips)[0].scopeSets, err)
	}

	e.DetachScope()
	if e.ScopeAttached() || len(e.Scope().SIDs) != 0 {
		t.Error("scope still on")
	}
	var takes [2]int
	for i, c := range *chips {
		takes[i] = c.scopeTakes
	}
	runFrames(t, e, 3)
	for i, c := range *chips {
		if c.scopeOn || c.scopeTakes != takes[i] {
			t.Errorf("chip %d: tap on %v, takes %d (was %d) after the detach", i, c.scopeOn, c.scopeTakes, takes[i])
		}
	}
}

func TestScopeMaskPicksTheSIDs(t *testing.T) {
	f := threeVoiceTune()
	f.version, f.second = 3, 0x42
	factory, chips := fakeFactory()
	e := scopeEngine(t, f, Config{NewChip: factory})
	e.Start(1)
	if err := e.SetScope(2); err != nil { // the second SID only
		t.Fatal(err)
	}
	if e.ScopeMask() != 2 || (*chips)[0].scopeOn || !(*chips)[1].scopeOn {
		t.Fatalf("mask %b", e.ScopeMask())
	}
	runFrames(t, e, 2)
	sc := e.Scope()
	if len(sc.SIDs) != 2 || len(sc.SIDs[0][0]) != 0 || len(sc.SIDs[1][0]) < 900 {
		t.Errorf("blocks: %d SIDs, %d and %d samples", len(sc.SIDs), len(sc.SIDs[0][0]), len(sc.SIDs[1][0]))
	}
	// Bits of SIDs the tune lacks are ignored.
	if err := e.SetScope(0xFF); err != nil || e.ScopeMask() != 3 {
		t.Fatalf("mask %b, err %v", e.ScopeMask(), err)
	}
	if err := e.SetScope(1); err != nil || e.ScopeMask() != 1 || (*chips)[1].scopeOn {
		t.Fatalf("mask %b", e.ScopeMask())
	}
	e.SetScope(0)
	if e.ScopeAttached() {
		t.Error("still on")
	}
}

func TestScopeSurvivesRestartAndSeek(t *testing.T) {
	factory, chips := fakeFactory()
	e := scopeEngine(t, threeVoiceTune(), Config{NewChip: factory})
	e.Start(1)
	e.AttachScope()
	runFrames(t, e, 4)
	e.Start(1)
	if !e.ScopeAttached() {
		t.Fatal("Start dropped the scope")
	}
	runFrames(t, e, 2)
	if got := len(e.Scope().SIDs[0][1]); got < 900 || got > 1000 {
		t.Errorf("%d samples in a block after the restart (stale data kept?)", got)
	}
	sets := (*chips)[0].scopeSets
	if err := e.SeekFrame(10); err != nil {
		t.Fatal(err)
	}
	if !e.ScopeAttached() || e.Frame() != 10 {
		t.Fatal("seek lost the scope or the position")
	}
	// The seek ran with the tap off: off, then on again.
	if (*chips)[0].scopeSets != sets+2 {
		t.Errorf("the seek called SetScope %d times, want 2", (*chips)[0].scopeSets-sets)
	}
	runFrames(t, e, 1)
	if e.Scope().Frame != 11 || len(e.Scope().SIDs[0][0]) < 900 {
		t.Error("no scope data after the seek")
	}
}

type scopeFailChip struct{ fakeChip }

func (c *scopeFailChip) SetScope(bool) error { return errors.New("no tap") }

func TestScopeFailureLeavesTheEngineIntact(t *testing.T) {
	e := scopeEngine(t, threeVoiceTune(), Config{NewChip: func(m Model) (Chip, error) { return &scopeFailChip{fakeChip{model: m}}, nil }})
	e.Start(1)
	if err := e.AttachScope(); err == nil {
		t.Fatal("no error from a chip without a tap")
	}
	if e.ScopeAttached() {
		t.Error("scope reported on after a failure")
	}
	runFrames(t, e, 2)
}

// The audio does not depend on the scope.
func TestScopeDoesNotChangeTheAudio(t *testing.T) {
	needChip(t)
	f := threeVoiceTune()
	ref := renderTune(t, f, Config{}, 30, false)
	e := scopeEngine(t, f, Config{})
	e.Start(1)
	if err := e.AttachScope(); err != nil {
		t.Fatal(err)
	}
	var got []int16
	for i := 0; i < 30; i++ {
		out, err := e.RunFrame()
		if err != nil {
			t.Fatal(err)
		}
		if n := len(e.Scope().SIDs[0][0]); n != len(out) {
			t.Fatalf("frame %d: %d scope samples for %d audio samples", i, n, len(out))
		}
		got = append(got, out...)
	}
	if hashOf(got) != hashOf(ref) {
		t.Error("the audio changed with the scope on")
	}
}

// A scope switched on in the middle of the song gives the same samples as one
// that was on from the start: the tap reads the running chip.
func TestScopeAttachedLateIsExact(t *testing.T) {
	needChip(t)
	for _, model := range []ModelChoice{Force6581, Force8580} {
		f := threeVoiceTune()
		early := scopeEngine(t, f, Config{Model: model})
		early.Start(1)
		early.AttachScope()
		late := scopeEngine(t, f, Config{Model: model})
		late.Start(1)
		for i := 0; i < 50; i++ {
			if i == 20 {
				if err := late.AttachScope(); err != nil {
					t.Fatal(err)
				}
			}
			early.RunFrame()
			late.RunFrame()
			if i < 20 {
				continue
			}
			a, b := early.Scope(), late.Scope()
			for v := 0; v < 3; v++ {
				// The first sample after the switch-on is a mean over part of its
				// cycles only; every other sample is the same.
				x, y := a.SIDs[0][v], b.SIDs[0][v]
				if i == 20 {
					x, y = x[1:], y[1:]
				}
				if hashOf(x) != hashOf(y) || len(x) < 900 {
					t.Fatalf("model %v frame %d voice %d: the late scope differs", model, i, v)
				}
			}
		}
	}
}

func rms(s []int16) float64 {
	var sum float64
	for _, v := range s {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(s)))
}

// highpass removes the slow drift of the output stage (a one-pole filter at
// about 80 Hz); the same filter applied to two signals keeps a linear relation
// between them.
func highpass(s []int16) []float64 {
	out := make([]float64, len(s))
	var prevIn, prevOut float64
	for i, v := range s {
		x := float64(v)
		prevOut = x - prevIn + 0.99*prevOut
		prevIn = x
		out[i] = prevOut
	}
	return out
}

// correlation of two equally long signals after the drift is taken away, at
// the best shift of up to 64 samples: the sinc resampler of the audio path
// delays its output by some samples, the tap does not.
func correlation(a, b []int16) float64 {
	x, y := highpass(a), highpass(b)
	best := -1.0
	for lag := -64; lag <= 64; lag++ {
		var xy, xx, yy float64
		for i := 200; i < len(x)-200; i++ {
			p, q := x[i], y[i+lag]
			xy += p * q
			xx += p * p
			yy += q * q
		}
		if r := xy / math.Sqrt(xx*yy); r > best {
			best = r
		}
	}
	return best
}

// Each voice of the tap follows what the voice alone sounds like. With no
// filter in the way (8580, nothing routed, a low volume against the soft
// clipper), the solo render is the tap voice scaled and offset.
func TestScopeVoiceFollowsTheSoloRender(t *testing.T) {
	needChip(t)
	f := threeVoiceTuneRoute(0x03, 0x00) // volume 3, no filter
	const frames = 60
	e := scopeEngine(t, f, Config{Model: Force8580})
	e.Start(1)
	e.AttachScope()
	var taps [3][]int16
	for i := 0; i < frames; i++ {
		e.RunFrame()
		for v, b := range e.Scope().SIDs[0] {
			if i >= 20 {
				taps[v] = append(taps[v], b...)
			}
		}
	}
	for v := 0; v < 3; v++ {
		solo := scopeEngine(t, f, Config{Model: Force8580})
		for j := 0; j < 3; j++ {
			solo.SetVoiceMute(0, j, j != v)
		}
		solo.Start(1)
		var ref []int16
		for i := 0; i < frames; i++ {
			out, _ := solo.RunFrame()
			if i >= 20 {
				ref = append(ref, out...)
			}
		}
		if len(ref) != len(taps[v]) {
			t.Fatalf("voice %d: %d solo samples, %d tap samples", v, len(ref), len(taps[v]))
		}
		if r := correlation(ref, taps[v]); r < 0.99 {
			t.Errorf("voice %d: the tap correlates %.4f with the solo render", v, r)
		}
		if rms(taps[v]) < 100 {
			t.Errorf("voice %d: RMS %.0f, expected a signal", v, rms(taps[v]))
		}
	}
}

// The voices of the tap add up to the mix when nothing is routed through the
// filter (8580 is linear).
func TestScopeVoicesAddUpToTheMix(t *testing.T) {
	needChip(t)
	e := scopeEngine(t, threeVoiceTuneRoute(0x03, 0x00), Config{Model: Force8580})
	e.Start(1)
	e.AttachScope()
	var mix, sum []int16
	for i := 0; i < 80; i++ {
		out, err := e.RunFrame()
		if err != nil {
			t.Fatal(err)
		}
		sc := e.Scope().SIDs[0]
		if i >= 40 {
			for k := range out {
				mix = append(mix, out[k])
				sum = append(sum, sc[0][k]+sc[1][k]+sc[2][k])
			}
		}
	}
	if r := correlation(mix, sum); r < 0.99 {
		t.Errorf("correlation of the mix with the sum of the voices is %.4f", r)
	}
}

// The tap follows the voice mute of the audio: a muted voice is silent.
func TestScopeOfAMutedVoiceIsSilent(t *testing.T) {
	needChip(t)
	e := scopeEngine(t, threeVoiceTune(), Config{Model: Force8580})
	e.SetVoiceMute(0, 1, true)
	e.Start(1)
	e.AttachScope()
	var loud, quiet []int16
	for i := 0; i < 20; i++ {
		e.RunFrame()
		sc := e.Scope().SIDs[0]
		if i >= 5 {
			loud = append(loud, sc[0]...)
			quiet = append(quiet, sc[1]...)
		}
	}
	if rms(quiet)*50 > rms(loud) {
		t.Errorf("muted voice RMS %.0f, voice 1 RMS %.0f", rms(quiet), rms(loud))
	}
}

func TestPlayerScope(t *testing.T) {
	p, out, chips := newTestPlayer(t, threeVoiceTune())
	if f := p.Scope(); len(f.SIDs) != 0 {
		t.Error("scope data before anything ran")
	}
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, p, out, 5)
	if f := p.Scope(); len(f.SIDs) != 0 {
		t.Error("scope data with the scope off")
	}
	p.SetScope(ScopeAll)
	deadline := time.Now().Add(5 * time.Second)
	var f ScopeFrame
	for time.Now().Before(deadline) {
		out.drain()
		if f = p.Scope(); len(f.SIDs) == 1 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if len(f.SIDs) != 1 || len(f.SIDs[0][2]) < 900 {
		t.Fatalf("scope %d SIDs", len(f.SIDs))
	}
	if len(*chips) != 1 {
		t.Errorf("%d chips", len(*chips))
	}
	if err := p.ScopeErr(); err != nil {
		t.Error(err)
	}
	p.SetScope(0)
	waitFrames(t, p, out, int(p.frame.Load())+3)
	if f := p.Scope(); len(f.SIDs) != 0 {
		t.Error("scope data after turning the scope off")
	}
	p.Stop()
	// Off while stopped: the request is applied at once.
	p.SetScope(ScopeAll)
	if !p.eng.ScopeAttached() {
		t.Error("scope not on for a stopped player")
	}
	p.SetScope(0)
	if p.eng.ScopeAttached() {
		t.Error("scope not off for a stopped player")
	}
}

func TestPlayerScopeFailureIsReported(t *testing.T) {
	e := scopeEngine(t, threeVoiceTune(), Config{NewChip: func(m Model) (Chip, error) { return &scopeFailChip{fakeChip{model: m}}, nil }})
	out := newFakeOut()
	p, err := NewPlayer(e, out)
	if err != nil {
		t.Fatal(err)
	}
	p.SetScope(ScopeAll)
	if p.ScopeErr() == nil {
		t.Error("no error reported")
	}
	if p.eng.ScopeAttached() {
		t.Error("on")
	}
}
