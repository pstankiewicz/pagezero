package sid

import (
	"bytes"
	"testing"
)

// levelChip is a fake chip that makes a constant sample, to see the mix.
type levelChip struct {
	fakeChip
	level int16
}

func (c *levelChip) Clock(cycles int, dst []int16) ([]int16, error) {
	before := len(dst)
	dst, err := c.fakeChip.Clock(cycles, dst)
	for i := before; i < len(dst); i++ {
		dst[i] = c.level
	}
	return dst, err
}

// levelFactory makes chips with the given levels in order of creation.
func levelFactory(levels ...int16) ChipFactory {
	i := 0
	return func(m Model) (Chip, error) {
		c := &levelChip{fakeChip: fakeChip{model: m}}
		if i < len(levels) {
			c.level = levels[i]
		}
		i++
		return c, nil
	}
}

func threeChips() sidFile {
	f := counterTune()
	f.version, f.second, f.third = 4, 0x42, 0x44
	return f
}

func oneFrame(t *testing.T, f sidFile, cfg Config) []int16 {
	t.Helper()
	e, err := NewEngine(mustParse(t, f), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Start(1)
	out, err := e.RunFrame()
	if err != nil {
		t.Fatal(err)
	}
	return append([]int16(nil), out...)
}

// all reports whether every even sample is l and every odd one r.
func isLR(s []int16, l, r int16) bool {
	if len(s) == 0 || len(s)%2 != 0 {
		return false
	}
	for i := 0; i < len(s); i += 2 {
		if s[i] != l || s[i+1] != r {
			return false
		}
	}
	return true
}

func TestStereoDefaults(t *testing.T) {
	const centre = int16(1000 * 23170 >> 15)
	// One chip: both channels at full level.
	out := oneFrame(t, counterTune(), Config{Channels: 2, NewChip: levelFactory(1000)})
	if !isLR(out, 1000, 1000) {
		t.Errorf("one chip: %v", out[:4])
	}
	// Two chips: first left, second right.
	f2 := counterTune()
	f2.version, f2.second = 3, 0x42
	out = oneFrame(t, f2, Config{Channels: 2, NewChip: levelFactory(1000, 2000)})
	if !isLR(out, 1000, 2000) {
		t.Errorf("two chips: %v", out[:4])
	}
	// Three chips: left, right, left (the standard layout of the SID file
	// format document).
	out = oneFrame(t, threeChips(), Config{Channels: 2, NewChip: levelFactory(1000, 2000, 4000)})
	if !isLR(out, 1000+4000, 2000) {
		t.Errorf("three chips: %v, want 5000 2000", out[:4])
	}
	// A chip put in the centre with the others panned is 3 dB down.
	out = oneFrame(t, threeChips(), Config{Channels: 2, Pan: [MaxSIDs]Pan{PanDefault, PanDefault, PanCentre}, NewChip: levelFactory(1000, 2000, 4000)})
	c3 := int16(4000 * 23170 >> 15)
	if !isLR(out, 1000+c3, 2000+c3) {
		t.Errorf("three chips, the third centred: %v, want %d %d", out[:4], 1000+c3, 2000+c3)
	}
	_ = centre
}

func TestStereoExplicitPanAndFoldDown(t *testing.T) {
	f2 := counterTune()
	f2.version, f2.second = 3, 0x42
	cases := []struct {
		name string
		cfg  Config
		l, r int16
	}{
		{"swapped", Config{Pan: [MaxSIDs]Pan{PanRight, PanLeft}}, 2000, 1000},
		{"both left", Config{Pan: [MaxSIDs]Pan{PanLeft, PanLeft}}, 3000, 0},
		{"both centre: full level, as in mono", Config{Pan: [MaxSIDs]Pan{PanCentre, PanCentre}}, 3000, 3000},
		{"one centre, one left: the centre is 3 dB down", Config{Pan: [MaxSIDs]Pan{PanLeft, PanCentre}}, 1000 + 2000*23170>>15, 2000 * 23170 >> 15},
		{"fold-down", Config{FoldDown: true}, 3000, 3000},
	}
	for _, tc := range cases {
		tc.cfg.Channels = 2
		tc.cfg.NewChip = levelFactory(1000, 2000)
		out := oneFrame(t, f2, tc.cfg)
		if !isLR(out, tc.l, tc.r) {
			t.Errorf("%s: %v, want %d %d", tc.name, out[:4], tc.l, tc.r)
		}
	}
	// Mono is the sum of all chips, with or without a pan.
	out := oneFrame(t, f2, Config{NewChip: levelFactory(1000, 2000), Pan: [MaxSIDs]Pan{PanLeft, PanRight}})
	for _, s := range out {
		if s != 3000 {
			t.Fatalf("mono sample %d, want 3000", s)
		}
	}
	// The sum saturates.
	out = oneFrame(t, f2, Config{Channels: 2, FoldDown: true, NewChip: levelFactory(30000, 30000)})
	if !isLR(out, 32767, 32767) {
		t.Errorf("saturation: %v", out[:4])
	}
	out = oneFrame(t, f2, Config{Channels: 2, FoldDown: true, NewChip: levelFactory(-30000, -30000)})
	if !isLR(out, -32768, -32768) {
		t.Errorf("negative saturation: %v", out[:4])
	}
}

func TestStereoLiveChanges(t *testing.T) {
	f2 := counterTune()
	f2.version, f2.second = 3, 0x42
	e, err := NewEngine(mustParse(t, f2), Config{Channels: 2, NewChip: levelFactory(1000, 2000)})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Start(1)
	if e.PanOf(0) != PanLeft || e.PanOf(1) != PanRight || e.Channels() != 2 {
		t.Fatalf("defaults %v %v", e.PanOf(0), e.PanOf(1))
	}
	frame := func() []int16 {
		out, _ := e.RunFrame()
		return out
	}
	if !isLR(frame(), 1000, 2000) {
		t.Fatal("start")
	}
	e.SetPan(0, PanRight)
	e.SetPan(1, PanLeft)
	if !isLR(frame(), 2000, 1000) {
		t.Error("pan change")
	}
	e.SetFoldDown(true)
	if !isLR(frame(), 3000, 3000) || !e.FoldDown() {
		t.Error("fold-down")
	}
	e.SetFoldDown(false)
	e.SetPan(0, PanDefault)
	e.SetPan(1, PanDefault)
	if !isLR(frame(), 1000, 2000) {
		t.Error("back to the default")
	}
	if e.SetPan(MaxSIDs, PanLeft) == nil || e.SetPan(0, Pan(9)) == nil {
		t.Error("bad pan accepted")
	}
}

func TestStereoConfigErrors(t *testing.T) {
	if _, err := NewEngine(mustParse(t, counterTune()), Config{Channels: 3, NewChip: newFake}); err == nil {
		t.Error("3 channels accepted")
	}
	if _, err := NewEngine(mustParse(t, counterTune()), Config{Channels: 2, Pan: [MaxSIDs]Pan{9}, NewChip: newFake}); err == nil {
		t.Error("pan 9 accepted")
	}
	if PanLeft.String() != "left" || PanCentre.String() != "centre" || PanRight.String() != "right" || PanDefault.String() != "default" {
		t.Error("pan names")
	}
}

func TestPlayerStereo(t *testing.T) {
	f2 := counterTune()
	f2.version, f2.second = 3, 0x42
	e, err := NewEngine(mustParse(t, f2), Config{Channels: 2, NewChip: levelFactory(1000, 2000)})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, err := NewPlayer(e, newFakeOut()); err == nil {
		t.Error("a mono output accepted by a stereo engine")
	}
	o := newFakeOut()
	o.channels = 2
	p, err := NewPlayer(e, o)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	if p.target != 2*DefaultSampleRate*DefaultBufferMs/1000 {
		t.Errorf("target %d samples", p.target)
	}
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, p, o, 5)
	p.SetFoldDown(true)
	if err := p.SetPan(0, PanRight); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, p, o, int(p.frame.Load())+5)
	p.Pause()
	p.SetFoldDown(false)
	if e.FoldDown() || e.PanOf(0) != PanRight {
		t.Errorf("requests not applied: fold %v pan %v", e.FoldDown(), e.PanOf(0))
	}
	if p.SetPan(MaxSIDs+5, PanLeft) == nil {
		t.Error("bad chip accepted")
	}
	// A mono engine does not take a stereo output.
	m, _ := newTestEngine(t, counterTune(), Config{})
	if _, err := NewPlayer(m, o); err == nil {
		t.Error("a stereo output accepted by a mono engine")
	}
}

// With the real chips: a two-SID tune in stereo has the first chip on the
// left only and the second on the right only, and the same samples as the
// mono mix when folded down.
func TestStereoWithReSIDfp(t *testing.T) {
	needChip(t)
	voice := func(base uint16) []byte {
		return cat(
			lda(0x0F), sta(base+0x18),
			lda(0x45), sta(base), lda(0x1D), sta(base+1),
			lda(0x00), sta(base+5), lda(0xF0), sta(base+6),
			lda(0x21), sta(base+4),
		)
	}
	// Only the first chip plays.
	f := sidFile{version: 3, second: 0x42, load: 0x1000, init: 0x1000, play: 0x1000 + 0x40, data: cat(voice(0xD400), rts())}
	f.data = append(f.data, bytes.Repeat([]byte{0x60}, 0x50)...)
	render := func(cfg Config) []int16 { return renderTune(t, f, cfg, 30, false) }
	st := render(Config{Channels: 2})
	// The left channel is the first chip alone: exactly what a one-chip tune
	// with the same code makes.
	f1 := f
	f1.version, f1.second = 2, 0
	solo := renderTune(t, f1, Config{}, 30, false)
	if len(st) != 2*len(solo) {
		t.Fatalf("%d stereo samples for %d mono", len(st), len(solo))
	}
	for i, s := range solo {
		if st[2*i] != s {
			t.Fatalf("left sample %d is %d, the first chip alone makes %d", i, st[2*i], s)
		}
	}
	mono := render(Config{})
	fold := render(Config{Channels: 2, FoldDown: true})
	if len(fold) != 2*len(mono) {
		t.Fatalf("%d fold-down samples for %d mono", len(fold), len(mono))
	}
	for i, m := range mono {
		if fold[2*i] != m || fold[2*i+1] != m {
			t.Fatalf("sample %d: fold-down %d %d, mono %d", i, fold[2*i], fold[2*i+1], m)
		}
	}
	checkGolden(t, "stereo, two chips (one playing), 6581 sinc, 30 frames", hashOf(st), goldenStereoHash)
}

const goldenStereoHash = "748ff0df1ff4f41cb6b38ebd25a658b4c17cfad32d04a1271997f8b5ccb45ddc"
