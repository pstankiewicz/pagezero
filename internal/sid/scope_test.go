package sid

import (
	"math"
	"testing"
	"time"
)

// threeVoiceTune plays three different voices through the low-pass filter
// (voice 1 filtered, the others direct); the play routine sweeps the pulse
// width of voice 2 so there is always something new to write.
func threeVoiceTune() sidFile { return threeVoiceTuneVol(0x1F) }

// threeVoiceTuneVol is threeVoiceTune with the given $D418 value.
func threeVoiceTuneVol(mode byte) sidFile {
	init := cat(
		lda(mode), sta(0xD418), // low-pass, volume
		lda(0x01), sta(0xD417), // voice 1 through the filter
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

func scopeEngine(t *testing.T, f sidFile, cfg Config) *Engine {
	t.Helper()
	e, err := NewEngine(mustParse(t, f), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

// While no scope is attached the engine makes no extra chip and does no extra
// work; attaching makes three chips per SID, detaching closes them.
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
		t.Fatalf("%d chips made without a scope, want 2", len(*chips))
	}
	if e.ScopeAttached() || len(e.Scope().SIDs) != 0 {
		t.Error("a scope exists before AttachScope")
	}
	for _, c := range *chips {
		if c.cycle != uint64(3*palFrame) {
			t.Errorf("chip at cycle %d", c.cycle)
		}
	}

	if err := e.AttachScope(); err != nil {
		t.Fatal(err)
	}
	if len(*chips) != 2+6 {
		t.Fatalf("%d chips after attach, want 8", len(*chips))
	}
	if err := e.AttachScope(); err != nil || len(*chips) != 8 {
		t.Fatalf("a second attach changed something: %v, %d chips", err, len(*chips))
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
		}
	}
	// Every scope chip saw the same writes as its main chip, one voice only
	// unmuted.
	for i := 0; i < 2; i++ {
		main := (*chips)[i]
		for v := 0; v < 3; v++ {
			sc := (*chips)[2+i*3+v]
			if sc.cycle != main.cycle {
				t.Errorf("scope chip %d/%d at cycle %d, main at %d", i, v, sc.cycle, main.cycle)
			}
			for j := 0; j < 3; j++ {
				if sc.mute[j] != (j != v) {
					t.Errorf("scope chip %d/%d: voice %d mute %v", i, v, j, sc.mute[j])
				}
			}
		}
	}
	main := (*chips)[0]
	for v := 0; v < 3; v++ {
		sc := (*chips)[2+v]
		// Count only the writes since the attach: the scope chip copies the
		// state, it does not see the earlier ones.
		if got, want := len(sc.writesTo(0x0A)), len(main.writesTo(0x0A)); got != 2 || want != 5 {
			t.Errorf("voice %d scope chip got %d pulse writes, main %d", v, got, want)
		}
	}

	e.DetachScope()
	if e.ScopeAttached() || len(e.Scope().SIDs) != 0 {
		t.Error("scope still attached")
	}
	for i, c := range (*chips)[2:] {
		if !c.closed {
			t.Errorf("scope chip %d not closed", i)
		}
	}
	if (*chips)[0].closed || (*chips)[1].closed {
		t.Error("a main chip was closed")
	}
	runFrames(t, e, 1)
	for _, c := range (*chips)[2:] {
		if c.cycle != 5*palFrame {
			t.Fatalf("a detached scope chip was clocked to %d", c.cycle)
		}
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
	for i, c := range (*chips)[1:] {
		if c.cycle != 0 {
			t.Errorf("scope chip %d not reset (cycle %d)", i, c.cycle)
		}
	}
	runFrames(t, e, 2)
	if got := len(e.Scope().SIDs[0][1]); got < 900 {
		t.Errorf("%d samples after restart", got)
	}
	n := len(*chips)
	if err := e.SeekFrame(10); err != nil {
		t.Fatal(err)
	}
	if !e.ScopeAttached() || e.Frame() != 10 {
		t.Fatal("seek lost the scope or the position")
	}
	// The seek ran without scope chips (they were closed and made again).
	if len(*chips) != n+3 {
		t.Errorf("%d chips after the seek, want %d", len(*chips), n+3)
	}
	for _, c := range (*chips)[1:n] {
		if !c.closed || c.cycle > 5*palFrame {
			t.Errorf("an old scope chip was kept running by the seek (cycle %d, closed %v)", c.cycle, c.closed)
		}
	}
	runFrames(t, e, 1)
	if e.Scope().Frame != 11 || len(e.Scope().SIDs[0][0]) < 900 {
		t.Error("no scope data after the seek")
	}
}

type failingFactory struct {
	made, failAt int
}

func (f *failingFactory) make(m Model) (Chip, error) {
	f.made++
	if f.made == f.failAt {
		return nil, ErrNoChip
	}
	return newFake(m)
}

func TestScopeAttachFailureLeavesTheEngineIntact(t *testing.T) {
	ff := &failingFactory{failAt: 3}
	e := scopeEngine(t, threeVoiceTune(), Config{NewChip: ff.make})
	e.Start(1)
	if err := e.AttachScope(); err == nil {
		t.Fatal("no error from a failing chip")
	}
	if e.ScopeAttached() {
		t.Error("scope reported attached after a failure")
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
		got = append(got, out...)
	}
	if hashOf(got) != hashOf(ref) {
		t.Error("the audio changed with the scope attached")
	}
}

// Each scope chip makes exactly what the voice alone sounds like: the same
// samples as an engine whose other two voices are muted.
func TestScopeChipEqualsTheSoloVoiceRender(t *testing.T) {
	needChip(t)
	f := threeVoiceTune()
	const frames = 40
	e := scopeEngine(t, f, Config{})
	e.Start(1)
	if err := e.AttachScope(); err != nil {
		t.Fatal(err)
	}
	var blocks [3][]int16
	for i := 0; i < frames; i++ {
		if _, err := e.RunFrame(); err != nil {
			t.Fatal(err)
		}
		for v, b := range e.Scope().SIDs[0] {
			blocks[v] = append(blocks[v], b...)
		}
	}
	var energy [3]float64
	for v := 0; v < 3; v++ {
		solo := scopeEngine(t, f, Config{})
		for j := 0; j < 3; j++ {
			solo.SetVoiceMute(0, j, j != v)
		}
		solo.Start(1)
		var ref []int16
		for i := 0; i < frames; i++ {
			out, err := solo.RunFrame()
			if err != nil {
				t.Fatal(err)
			}
			ref = append(ref, out...)
		}
		// The main chip makes one sample more or less per frame than a
		// chip clocked in one piece would; both sides here are clocked
		// the same way, so they are equal.
		if len(blocks[v]) != len(ref) || hashOf(blocks[v]) != hashOf(ref) {
			t.Errorf("voice %d: scope (%d samples) differs from the solo render (%d samples)", v, len(blocks[v]), len(ref))
		}
		for _, s := range blocks[v][4800:] {
			energy[v] += float64(s) * float64(s)
		}
	}
	for v, en := range energy {
		if rms := math.Sqrt(en / float64(len(blocks[v])-4800)); rms < 300 {
			t.Errorf("voice %d: RMS %.0f, expected a signal", v, rms)
		}
	}
}

// A scope attached in the middle of a song starts from the state of the main
// chip: after the filters settle it agrees with a scope that was there from
// the start.
func TestScopeAttachedLateConverges(t *testing.T) {
	needChip(t)
	f := threeVoiceTune()
	early := scopeEngine(t, f, Config{})
	early.Start(1)
	early.AttachScope()
	late := scopeEngine(t, f, Config{})
	late.Start(1)
	var diff, sig [3]float64
	for i := 0; i < 80; i++ {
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
		if settling := i+1 < 20+ScopeSettleFrames; b.Settling != settling || a.Settling {
			t.Fatalf("frame %d: Settling is %v (early %v), want %v", i, b.Settling, a.Settling, settling)
		}
		if i < 20+ScopeSettleFrames+10 {
			continue
		}
		for v := 0; v < 3; v++ {
			x, y := a.SIDs[0][v], b.SIDs[0][v]
			if len(x) != len(y) {
				t.Fatalf("frame %d voice %d: %d and %d samples", i, v, len(x), len(y))
			}
			for k := range x {
				d := float64(x[k]) - float64(y[k])
				diff[v] += d * d
				sig[v] += float64(x[k]) * float64(x[k])
			}
		}
	}
	// The filtered voice 0 is nearly silent; judge every voice against the
	// loudest one.
	loud := math.Max(sig[0], math.Max(sig[1], sig[2]))
	for v := 0; v < 3; v++ {
		if diff[v] > loud/10000 {
			t.Errorf("voice %d: error energy %.3g against a signal of %.3g", v, diff[v], loud)
		}
	}
}

// The three voices of a chip are what the main chip mixes: with the filter
// off and nothing else on, the sum of the solo voices is the mix (up to the
// non-linear parts of the chip, so the sum is checked by correlation).
func TestScopeVoicesAddUpToTheMix(t *testing.T) {
	needChip(t)
	// A low volume keeps the soft clipper of the output stage out of it.
	e := scopeEngine(t, threeVoiceTuneVol(0x13), Config{Model: Force8580})
	e.Start(1)
	e.AttachScope()
	var mix, sum []float64
	for i := 0; i < 60; i++ {
		out, err := e.RunFrame()
		if err != nil {
			t.Fatal(err)
		}
		sc := e.Scope().SIDs[0]
		n := len(out)
		for k := 0; k < n; k++ {
			s := 0.0
			for v := 0; v < 3; v++ {
				if k < len(sc[v]) {
					s += float64(sc[v][k])
				}
			}
			if i >= 30 { // after the start-up offsets of the idle voices are gone
				mix = append(mix, float64(out[k]))
				sum = append(sum, s)
			}
		}
	}
	// Each chip has its own offset, so correlate what is left after the
	// mean is taken away.
	var mx, my float64
	for i := range mix {
		mx += mix[i]
		my += sum[i]
	}
	mx /= float64(len(mix))
	my /= float64(len(mix))
	var xy, xx, yy float64
	for i := range mix {
		a, b := mix[i]-mx, sum[i]-my
		xy += a * b
		xx += a * a
		yy += b * b
	}
	if r := xy / math.Sqrt(xx*yy); r < 0.98 {
		t.Errorf("correlation of the mix with the sum of the voices is %.3f", r)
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
	if n := len(*chips); n != 1 {
		t.Fatalf("%d chips while playing without a scope", n)
	}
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
	if len(f.SIDs) != 1 || len((*chips)) != 4 {
		t.Fatalf("scope %d SIDs, %d chips", len(f.SIDs), len(*chips))
	}
	if len(f.SIDs[0][2]) < 900 {
		t.Errorf("%d samples in a block", len(f.SIDs[0][2]))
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
		t.Error("scope not attached on a stopped player")
	}
	p.SetScope(0)
	if p.eng.ScopeAttached() {
		t.Error("scope not detached on a stopped player")
	}
}

func TestPlayerScopeFailureIsReported(t *testing.T) {
	ff := &failingFactory{failAt: 2}
	e := scopeEngine(t, threeVoiceTune(), Config{NewChip: ff.make})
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
		t.Error("attached")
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
	if len(*chips) != 2+3 || e.ScopeMask() != 2 {
		t.Fatalf("%d chips, mask %b", len(*chips), e.ScopeMask())
	}
	runFrames(t, e, 2)
	sc := e.Scope()
	if len(sc.SIDs) != 2 || len(sc.SIDs[0][0]) != 0 || len(sc.SIDs[1][0]) < 900 {
		t.Errorf("blocks: %d SIDs, %d and %d samples", len(sc.SIDs), len(sc.SIDs[0][0]), len(sc.SIDs[1][0]))
	}
	// Chip 0 now too; bits of SIDs the tune lacks are ignored.
	if err := e.SetScope(0xFF); err != nil || e.ScopeMask() != 3 || len(*chips) != 2+6 {
		t.Fatalf("mask %b, %d chips, err %v", e.ScopeMask(), len(*chips), err)
	}
	// Dropping SID 1 closes its chips and keeps the others.
	if err := e.SetScope(1); err != nil || e.ScopeMask() != 1 {
		t.Fatal(err)
	}
	closed := 0
	for _, c := range (*chips)[2:] {
		if c.closed {
			closed++
		}
	}
	if closed != 3 {
		t.Errorf("%d scope chips closed, want 3", closed)
	}
	e.SetScope(0)
	if e.ScopeAttached() {
		t.Error("still attached")
	}
}
