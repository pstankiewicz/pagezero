package sid

import (
	"math"
	"testing"
)

// A tiny assembler for MUS streams, from the published bit layout of the
// commands. Everything here is synthetic music.

const (
	durWhole   = 2
	durHalf    = 3
	durQuarter = 4
	durEighth  = 5
	durSixt    = 6
	durThirty2 = 7
	dur64      = 0
)

type musStream []byte

func (s musStream) cmd(c, o byte) musStream { return append(s, c, o) }

// note: letter 1..7 is C D E F G A B, 0 is a rest.
func (s musStream) note(dur int, flags byte, letter int, octave int, acc byte) musStream {
	if acc == 0 {
		acc = 2 // normal
	}
	return s.cmd(byte(dur)<<2|flags, acc<<6|byte(^octave&7)<<3|byte(letter))
}

const (
	flDot    = 0x20
	flTie    = 0x40
	flDouble = 0x80
)

func (s musStream) tempo(v byte) musStream     { return s.cmd(0x06, v) }
func (s musStream) vol(v byte) musStream       { return s.cmd(0x01, v<<4|0x0E) }
func (s musStream) atk(v byte) musStream       { return s.cmd(0x01, v<<3|0x04) }
func (s musStream) sus(v byte) musStream       { return s.cmd(0x01, 0x80|v<<3|0x04) }
func (s musStream) dcy(v byte) musStream       { return s.cmd(0x01, v<<4) }
func (s musStream) rel(v byte) musStream       { return s.cmd(0x01, v<<4|0x08) }
func (s musStream) wave(v byte) musStream      { return s.cmd(0x01, v<<5|0x07) }
func (s musStream) pw(v int) musStream         { return s.cmd(byte(v>>8)<<4|0x02, byte(v)) }
func (s musStream) filtMode(v byte) musStream  { return s.cmd(0x01, v<<5|0x17) }
func (s musStream) res(v byte) musStream       { return s.cmd(0x01, v<<4|0x0A) }
func (s musStream) filtOn() musStream          { return s.cmd(0x01, 0x1B) }
func (s musStream) cutoff(v byte) musStream    { return s.cmd(0x0E, v) }
func (s musStream) sync() musStream            { return s.cmd(0x01, 0x3B) }
func (s musStream) ring() musStream            { return s.cmd(0x01, 0x5B) }
func (s musStream) head(n byte) musStream      { return s.cmd(0x36, n) }
func (s musStream) tail() musStream            { return s.cmd(0x01, 0x0F) }
func (s musStream) def(n byte) musStream       { return s.cmd(0x01, n<<4|0x06) }
func (s musStream) end() musStream             { return s.cmd(0x01, 0x2F) }
func (s musStream) call(n byte) musStream      { return s.cmd(0x01, n<<4|0x02) }
func (s musStream) transpose(v int8) musStream { return s.cmd(0xA6, byte(v)) }
func (s musStream) detune(v int) musStream     { return s.cmd(byte(v>>8&0xF)<<4|0x0A, byte(v)) }
func (s musStream) hlt() musStream             { return s.cmd(0x01, 0x4F) }
func (s musStream) lfo(pulse bool) musStream   { return s.cmd(0x01, 0x63|b2b(pulse)<<3) }
func (s musStream) rup(a byte) musStream       { return s.cmd(0x01, a<<3|1) }
func (s musStream) rdn(a byte) musStream       { return s.cmd(0x01, a<<3|5) }
func (s musStream) src(a byte) musStream       { return s.cmd(0x01, a<<5|0x1F) }
func (s musStream) dst(a byte) musStream       { return s.cmd(0x01, 0x80|a<<5|0x0F) }
func (s musStream) sca(v int8) musStream       { return s.cmd(0x6E, byte(v)) }
func (s musStream) max(v byte) musStream       { return s.cmd(0xE6, v) }
func (s musStream) jif(timer int) musStream {
	return s.cmd(byte(timer&0xC0)|0x3E, byte(timer>>8))
}
func (s musStream) utl(v byte) musStream        { return s.cmd(0x16, v) }
func (s musStream) utv(v byte) musStream        { return s.cmd(0xF6, v) }
func (s musStream) flg(v byte) musStream        { return s.cmd(0x46, v) }
func (s musStream) aux(v byte) musStream        { return s.cmd(0xB6, v) }
func (s musStream) aut(v int8) musStream        { return s.cmd(0x96, byte(v)) }
func (s musStream) ms(n int) musStream          { return s.cmd(byte(n>>8)<<6|0x1E, byte(n)) }
func (s musStream) voice3Off(on bool) musStream { return s.cmd(0x01, 0x23|b2b(on)<<3) }
func (s musStream) pvOff(off bool) musStream    { return s.cmd(0x01, 0x73|b2b(off)<<3) }
func (s musStream) bmp(down bool) musStream     { return s.cmd(0x01, b2b(down)<<3|3) }

func b2b(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// mus builds a whole MUS file from three streams (each is ended with HLT if
// it is not already) and credits.
func mus(v1, v2, v3 musStream, credits string) []byte {
	fix := func(s musStream) musStream {
		if len(s) < 2 || s[len(s)-2] != 0x01 || s[len(s)-1] != 0x4F {
			s = s.hlt()
		}
		return s
	}
	v1, v2, v3 = fix(v1), fix(v2), fix(v3)
	b := []byte{0x00, 0x09, byte(len(v1)), byte(len(v1) >> 8), byte(len(v2)), byte(len(v2) >> 8), byte(len(v3)), byte(len(v3) >> 8)}
	b = append(b, v1...)
	b = append(b, v2...)
	b = append(b, v3...)
	b = append(b, credits...)
	return append(b, 0)
}

func musEngine(t *testing.T, data []byte, str []byte, cfg Config) (*Engine, *[]*fakeChip) {
	t.Helper()
	tune, err := ParseMUS(data, str)
	if err != nil {
		t.Fatal(err)
	}
	factory, chips := fakeFactory()
	if cfg.NewChip == nil {
		cfg.NewChip = factory
	}
	e, err := NewEngine(tune, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	return e, chips
}

// jiffyOf returns the number of the jiffy a register write belongs to: the
// player runs at the cycle k*period and its writes follow within a few
// hundred cycles.
func jiffyOf(c uint64) int { return int(c / musJiffyPAL) }

func TestMUSFrequencies(t *testing.T) {
	for _, clock := range []uint64{985248, 1022727} {
		for midi := 12; midi <= 107; midi++ {
			hz := 440 * math.Pow(2, float64(midi-69)/12)
			want := math.Round(hz * 16777216 / float64(clock))
			if want > 0xFFFF {
				want = 0xFFFF
			}
			if got := musFreq(midi, clock); math.Abs(float64(got)-want) > 1 {
				t.Errorf("clock %d note %d: register %d, want %.0f", clock, midi, got, want)
			}
		}
	}
	if got := musFreq(69, 985248); got != 7493 {
		t.Errorf("A4 at the PAL clock: %d, want 7493", got)
	}
}

func TestMUSParse(t *testing.T) {
	v := musStream{}.note(durQuarter, 0, 1, 4, 0)
	data := mus(v, nil, nil, "")
	if _, err := ParseMUS(data, nil); err != nil {
		t.Fatal(err)
	}
	tune, err := ParseMUS(mus(v, nil, nil, ""), nil)
	if err != nil || !tune.MUS || tune.Songs != 1 || tune.SIDCount() != 1 {
		t.Fatalf("%+v %v", tune, err)
	}
	// Credits: PETSCII lines, with the title and the author from the first two.
	credits := []byte{'S', 'O', 'N', 'G', 0x0D, 'B', 'Y', ' ', 'M', 'E', 0x0D, 0xC1, 0xC2, 0x0D, 0x0D}
	tune, err = ParseMUS(mus(v, nil, nil, string(credits)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tune.Comment) != 3 || tune.Title != "SONG" || tune.Author != "BY ME" || tune.Released != "AB" {
		t.Errorf("credits %q title %q author %q", tune.Comment, tune.Title, tune.Author)
	}
	// Stereo: a second file adds the SID at $D500.
	tune, err = ParseMUS(data, data)
	if err != nil || tune.SIDCount() != 2 || tune.ExtraSIDs[0] != 0xD500 {
		t.Errorf("stereo: %+v %v", tune, err)
	}
	// Damage.
	bad := map[string][]byte{
		"short":         data[:5],
		"voice too big": append([]byte{0, 9, 0xFF, 0xFF, 2, 0, 2, 0}, 1, 0x4F),
		"odd size":      {0, 9, 3, 0, 2, 0, 2, 0, 1, 0x4F, 0, 1, 0x4F, 1, 0x4F},
		"no HLT":        {0, 9, 2, 0, 2, 0, 2, 0, 0, 0, 1, 0x4F, 1, 0x4F},
		"zero size":     {0, 9, 0, 0, 2, 0, 2, 0, 1, 0x4F, 1, 0x4F},
	}
	for name, b := range bad {
		if _, err := ParseMUS(b, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseMUS(data, []byte{1, 2, 3}); err == nil {
		t.Error("garbage second file accepted")
	}
	if _, err := ParseMUS(make([]byte, MaxFileSize+1), nil); err == nil {
		t.Error("huge file accepted")
	}
}

func TestMUSNoteTimingAndRegisters(t *testing.T) {
	v1 := musStream{}.tempo(0x40).vol(9).atk(3).dcy(4).sus(12).rel(5).pw(0x123).
		note(durQuarter, 0, 1, 4, 0). // C4: 16 jiffies at tempo $40
		note(durQuarter, 0, 6, 4, 0)  // A4
	e, chips := musEngine(t, mus(v1, nil, nil, ""), nil, Config{})
	runFrames(t, e, 40) // 40 PAL frames = 40 jiffies
	c := (*chips)[0]
	ctl := c.writesTo(0x04)
	// Gate on in jiffy 1, off in jiffy 16 (the last one), on again in 17, off
	// in 32, then the voice halts.
	var on, off []int
	for _, w := range ctl {
		if w.Val&1 != 0 {
			on = append(on, jiffyOf(w.Cycle))
		} else if len(on) > 0 {
			off = append(off, jiffyOf(w.Cycle))
		}
	}
	if len(on) != 2 || on[0] != 1 || on[1] != 17 {
		t.Errorf("gate on in jiffies %v, want 1 and 17", on)
	}
	if len(off) < 2 || off[0] != 16 || off[1] != 32 {
		t.Errorf("gate off in jiffies %v, want 16 and 32 (then the halt)", off)
	}
	if ctl[0].Val != 0x41 {
		t.Errorf("control %02X, want pulse and gate $41", ctl[0].Val)
	}
	check := func(reg uint8, want byte, what string) {
		t.Helper()
		if w := c.writesTo(reg); len(w) == 0 || w[0].Val != want {
			t.Errorf("%s (reg $%02X): %+v, want first write %02X", what, reg, w, want)
		}
	}
	check(0x05, 3<<4|4, "attack and decay")
	check(0x06, 12<<4|5, "sustain and release")
	check(0x02, 0x23, "pulse width low")
	check(0x03, 0x01, "pulse width high")
	check(0x18, 0x09, "volume")
	if w := c.writesTo(0x01); len(w) < 2 || int(w[0].Val)<<8 != musFreq(60, 985248)&0xFF00 || int(w[len(w)-1].Val)<<8 != musFreq(69, 985248)&0xFF00 {
		t.Errorf("frequency high bytes %+v", w)
	}
	if w := c.writesTo(0x00); len(w) < 2 || int(w[0].Val) != musFreq(60, 985248)&0xFF {
		t.Errorf("frequency low bytes %+v", w)
	}
}

func TestMUSDurations(t *testing.T) {
	cases := []struct {
		name  string
		tempo byte
		dur   int
		flags byte
		want  int
	}{
		{"whole", 0x40, durWhole, 0, 64},
		{"half", 0x40, durHalf, 0, 32},
		{"quarter", 0x40, durQuarter, 0, 16},
		{"eighth", 0x40, durEighth, 0, 8},
		{"16th", 0x40, durSixt, 0, 4},
		{"32nd", 0x40, durThirty2, 0, 2},
		{"64th", 0x40, dur64, 0, 1},
		{"dotted quarter", 0x40, durQuarter, flDot, 24},
		{"double dotted quarter", 0x40, durQuarter, flDouble, 28},
		{"tempo $18 quarter", 0x18, durQuarter, 0, 6},
		{"too short is one jiffy", 0x08, dur64, 0, 1},
	}
	for _, tc := range cases {
		v := musStream{}.tempo(tc.tempo).note(tc.dur, tc.flags, 1, 4, 0).note(durQuarter, 0, 3, 4, 0)
		e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
		runFrames(t, e, 100)
		var on []int
		for _, w := range (*chips)[0].writesTo(0x04) {
			if w.Val&1 != 0 {
				on = append(on, jiffyOf(w.Cycle))
			}
		}
		if len(on) != 2 || on[1]-on[0] != tc.want {
			t.Errorf("%s: gate on in jiffies %v, want %d apart", tc.name, on, tc.want)
		}
	}
}

// Pitch: octave, accidental, transpose and detune.
func TestMUSPitch(t *testing.T) {
	v := musStream{}.tempo(0x10).
		note(durQuarter, 0, 1, 4, 0). // C4
		note(durQuarter, 0, 1, 5, 0). // C5
		note(durQuarter, 0, 1, 4, 1). // C#4
		note(durQuarter, 0, 3, 4, 3). // Eb4
		transpose(2).
		note(durQuarter, 0, 1, 4, 0). // C4 + 2
		transpose(0).detune(5).
		note(durQuarter, 0, 1, 4, 0)
	e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 40)
	c := (*chips)[0]
	var got []int
	lo, hi := c.writesTo(0), c.writesTo(1)
	// Rebuild the register values in time order from the two byte streams.
	var l, h int
	for _, w := range c.writes {
		switch w.Reg {
		case 0:
			l = int(w.Val)
		case 1:
			h = int(w.Val)
		case 4:
			if w.Val&1 != 0 {
				got = append(got, h<<8|l)
			}
		}
	}
	_ = lo
	_ = hi
	want := []int{musFreq(60, 985248), musFreq(72, 985248), musFreq(61, 985248), musFreq(63, 985248), musFreq(62, 985248), musFreq(60, 985248) + 5}
	if len(got) != len(want) {
		t.Fatalf("%d notes, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("note %d: register %d, want %d", i, got[i], want[i])
		}
	}
}

func TestMUSRestsAndTies(t *testing.T) {
	v := musStream{}.tempo(0x10).
		note(durQuarter, 0, 1, 4, 0).
		note(durQuarter, 0, 0, 4, 0). // rest
		note(durQuarter, flTie, 3, 4, 0).
		note(durQuarter, 0, 5, 4, 0)
	e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 30)
	var states []byte
	for _, w := range (*chips)[0].writesTo(0x04) {
		states = append(states, w.Val&1)
	}
	// on (C), off (release), off (rest), on (E, tied), no off before G,
	// on (G, no retrigger), off, halt off.
	gateOn := 0
	for _, s := range states {
		if s == 1 {
			gateOn++
		}
	}
	// The tied E keeps the gate on into G: G does not make a new on-write of
	// the control register with a gate off between.
	e1, e2 := -1, -1
	for i, w := range (*chips)[0].writesTo(0x04) {
		if w.Val&1 == 0 {
			continue
		}
		if jiffyOf(w.Cycle) == 9 {
			e1 = i
		}
		if jiffyOf(w.Cycle) == 13 {
			e2 = i
		}
	}
	if e1 < 0 {
		t.Fatalf("no note at jiffy 9: %v", states)
	}
	if e2 >= 0 && gateOn > 3 {
		t.Errorf("the tied note was retriggered: gate-on writes %d, states %v", gateOn, states)
	}
}

func TestMUSRepeatsAndPhrases(t *testing.T) {
	count := func(c *fakeChip) int {
		n := 0
		for _, w := range c.writesTo(0x04) {
			if w.Val&1 != 0 {
				n++
			}
		}
		return n
	}
	// HED 3 plays the section three times.
	v := musStream{}.tempo(0x10).head(3).note(durQuarter, 0, 1, 4, 0).tail().note(durQuarter, 0, 5, 4, 0)
	e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 60)
	if n := count((*chips)[0]); n != 4 {
		t.Errorf("repeat of 3 plus one note: %d notes, want 4", n)
	}
	// Nested.
	v = musStream{}.tempo(0x10).head(2).head(3).note(durQuarter, 0, 1, 4, 0).tail().note(durQuarter, 0, 2, 4, 0).tail()
	e, chips = musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 100)
	if n := count((*chips)[0]); n != 8 {
		t.Errorf("nested repeats: %d notes, want 2*(3+1) = 8", n)
	}
	// HED 0 never ends.
	v = musStream{}.tempo(0x10).head(0).note(durQuarter, 0, 1, 4, 0).tail()
	e, chips = musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 100)
	if n := count((*chips)[0]); n < 20 {
		t.Errorf("endless repeat: %d notes in 100 jiffies", n)
	}
	// A phrase is defined, not played, where DEF stands; CALL plays it.
	v = musStream{}.tempo(0x10).
		def(5).note(durQuarter, 0, 1, 4, 0).note(durQuarter, 0, 2, 4, 0).end().
		call(5).call(5).
		note(durQuarter, 0, 7, 4, 0)
	e, chips = musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 80)
	if n := count((*chips)[0]); n != 5 {
		t.Errorf("phrase called twice plus a note: %d notes, want 5", n)
	}
}

func TestMUSGlobalRegisters(t *testing.T) {
	v1 := musStream{}.filtMode(3).res(7).filtOn().cutoff(0x90).wave(5).sync().ring().
		note(durQuarter, 0, 1, 4, 0)
	v2 := musStream{}.filtOn().note(durQuarter, 0, 1, 4, 0)
	e, chips := musEngine(t, mus(v1, v2, nil, ""), nil, Config{})
	runFrames(t, e, 5)
	c := (*chips)[0]
	last := func(reg uint8) byte {
		w := c.writesTo(reg)
		if len(w) == 0 {
			t.Fatalf("no write to $%02X", reg)
		}
		return w[len(w)-1].Val
	}
	if got := last(0x17); got != 7<<4|0x03 {
		t.Errorf("resonance and routing $%02X, want $73", got)
	}
	if got := last(0x18); got != 3<<4|0x0F {
		t.Errorf("mode and volume $%02X, want $3F", got)
	}
	if got := last(0x16); got != 0x90 {
		t.Errorf("cutoff $%02X", got)
	}
	// Triangle and pulse (5), sync and ring.
	if got := c.writesTo(0x04)[0].Val; got != 0x50|0x06|0x01 {
		t.Errorf("control $%02X, want $57", got)
	}
}

func TestMUSHaltSilencesAndStopsWriting(t *testing.T) {
	v := musStream{}.tempo(0x10).note(durQuarter, 0, 1, 4, 0)
	e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 10)
	c := (*chips)[0]
	n := len(c.writes)
	if last := c.writesTo(0x04); last[len(last)-1].Val&1 != 0 {
		t.Error("the gate is still on after HLT")
	}
	runFrames(t, e, 20)
	if len(c.writes) != n {
		t.Errorf("%d more writes after every voice halted", len(c.writes)-n)
	}
}

// A stream that loops without a note cannot hang the player.
func TestMUSCommandLoopDoesNotHang(t *testing.T) {
	v := musStream{}.head(0).vol(5).tail()
	e, _ := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 3)
	// Recursion through phrases too.
	v = musStream{}.def(0).call(0).end().call(0).note(durQuarter, 0, 1, 4, 0)
	e, _ = musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 3)
}

func TestMUSNTSCJiffy(t *testing.T) {
	v := musStream{}.tempo(0x10).note(durQuarter, 0, 1, 4, 0).note(durQuarter, 0, 1, 4, 0)
	tune, err := ParseMUS(mus(v, nil, nil, ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	factory, chips := fakeFactory()
	e, err := NewEngine(tune, Config{NewChip: factory, Video: VideoNTSC})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	e.Start(1)
	runFrames(t, e, 20)
	var on []uint64
	for _, w := range (*chips)[0].writesTo(0x04) {
		if w.Val&1 != 0 {
			on = append(on, w.Cycle)
		}
	}
	if len(on) != 2 {
		t.Fatalf("%d notes", len(on))
	}
	// The first note writes its registers before the control register, the
	// second only the control register: up to 60 cycles of difference.
	if d := int64(on[1] - on[0]); d < 4*musJiffyNTSC-60 || d > 4*musJiffyNTSC+60 {
		t.Errorf("four jiffies took %d cycles, want %d", d, 4*musJiffyNTSC)
	}
}

func TestMUSStereoUsesTheSecondChip(t *testing.T) {
	a := mus(musStream{}.note(durQuarter, 0, 1, 4, 0), nil, nil, "")
	b := mus(musStream{}.note(durQuarter, 0, 5, 4, 0), nil, nil, "")
	e, chips := musEngine(t, a, b, Config{})
	runFrames(t, e, 3)
	if len(*chips) != 2 {
		t.Fatalf("%d chips", len(*chips))
	}
	f0, f1 := (*chips)[0].writesTo(0), (*chips)[1].writesTo(0)
	if len(f0) == 0 || len(f1) == 0 || f0[0].Val == f1[0].Val {
		t.Errorf("the chips got %+v and %+v", f0, f1)
	}
}

// A PSID file with the MUS flag carries the MUS data and plays it.
func TestMUSInAPSIDFile(t *testing.T) {
	data := mus(musStream{}.note(durQuarter, 0, 1, 4, 0), nil, nil, "")
	for _, withLoad := range []bool{false, true} {
		d := data
		if !withLoad {
			d = data[2:]
		}
		f := sidFile{load: 0x0900, init: 0, play: 0, flags: 1, data: d}
		tune, err := Parse(f.bytes())
		if err != nil || !tune.MUS || len(tune.mus) != 1 {
			t.Fatalf("withLoad=%v: %v", withLoad, err)
		}
		factory, chips := fakeFactory()
		e, err := NewEngine(tune, Config{NewChip: factory})
		if err != nil {
			t.Fatal(err)
		}
		e.Start(1)
		runFrames(t, e, 3)
		if len((*chips)[0].writesTo(0x04)) == 0 {
			t.Errorf("withLoad=%v: nothing played", withLoad)
		}
		e.Close()
	}
	// MUS flag with data that is not MUS.
	bad := sidFile{load: 0x0900, init: 0x0900, flags: 1, data: []byte{1, 2, 3, 4, 5, 6, 7, 8}}
	if _, err := Parse(bad.bytes()); err == nil {
		t.Error("garbage with the MUS flag accepted")
	}
}

func TestMUSRestartAndSeek(t *testing.T) {
	v := musStream{}.tempo(0x10).head(0).note(durQuarter, 0, 1, 4, 0).note(durQuarter, 0, 5, 4, 0).tail()
	e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 30)
	n1 := len((*chips)[0].writes)
	if err := e.SeekFrame(30); err != nil {
		t.Fatal(err)
	}
	if e.Frame() != 30 || len((*chips)[0].writes) != n1 {
		t.Errorf("seek to the same frame: frame %d, %d writes (was %d)", e.Frame(), len((*chips)[0].writes), n1)
	}
}

func TestMUSEffectsMoveTheRegisters(t *testing.T) {
	distinct := func(c *fakeChip, reg uint8) int {
		seen := map[byte]bool{}
		for _, w := range c.writesTo(reg) {
			seen[w.Val] = true
		}
		return len(seen)
	}
	// Vibrato: the frequency moves around the note.
	v := musStream{}.tempo(0x80).cmd(0x76, 100).cmd(0x86, 20).note(durWhole, 0, 1, 4, 0)
	e, chips := musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 60)
	if n := distinct((*chips)[0], 0); n < 4 {
		t.Errorf("vibrato: %d distinct low bytes", n)
	}
	// Portamento: from the first note to the second, step by step.
	v = musStream{}.tempo(0x20).note(durQuarter, 0, 1, 3, 0).cmd(1<<2|3, 0x00).note(durQuarter, 0, 1, 5, 0)
	e, chips = musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 30)
	if n := len((*chips)[0].writesTo(1)); n < 4 {
		t.Errorf("portamento: %d writes of the high byte, want a slide", n)
	}
	// Pulse sweep and pulse vibrato.
	v = musStream{}.tempo(0x40).cmd(0x56, 5).cmd(0xC6, 20).note(durHalf, 0, 1, 4, 0)
	e, chips = musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 40)
	if n := distinct((*chips)[0], 2); n < 4 {
		t.Errorf("pulse sweep: %d distinct values", n)
	}
	// Filter sweep.
	v = musStream{}.tempo(0x40).cmd(0x0E, 10).cmd(0x66, 3).note(durHalf, 0, 1, 4, 0)
	e, chips = musEngine(t, mus(v, nil, nil, ""), nil, Config{})
	runFrames(t, e, 40)
	if n := distinct((*chips)[0], 0x16); n < 4 {
		t.Errorf("filter sweep: %d distinct cutoffs", n)
	}
}

// Arbitrary command bytes never crash or hang the player.
func TestMUSRandomStreams(t *testing.T) {
	x := uint32(12345)
	rnd := func() byte {
		x = x*1664525 + 1013904223
		return byte(x >> 24)
	}
	for i := 0; i < 60; i++ {
		var v [3]musStream
		for j := range v {
			n := 2 + int(rnd())%60
			for k := 0; k < n; k++ {
				v[j] = v[j].cmd(rnd(), rnd())
			}
		}
		e, _ := musEngine(t, mus(v[0], v[1], v[2], ""), nil, Config{})
		runFrames(t, e, 20)
	}
}

// With the real chip: sound, the same every time, and equal to a pinned hash.
func TestMUSWithReSIDfp(t *testing.T) {
	needChip(t)
	v1 := musStream{}.tempo(0x10).vol(15).atk(0).dcy(6).sus(10).rel(4).pw(0x600).
		head(0).note(durQuarter, 0, 1, 4, 0).note(durQuarter, 0, 3, 4, 0).note(durQuarter, flDot, 5, 4, 0).note(durEighth, 0, 0, 4, 0).tail()
	v2 := musStream{}.tempo(0x10).wave(2).atk(1).sus(12).rel(6).filtOn().
		head(0).note(durHalf, 0, 1, 3, 0).note(durHalf, 0, 5, 3, 0).tail()
	v3 := musStream{}.tempo(0x10).wave(1).head(0).note(durEighth, 0, 1, 5, 0).note(durEighth, 0, 5, 5, 0).tail()
	data := mus(v1, v2, v3, "")
	render := func() []int16 {
		e, _ := musEngine(t, data, nil, Config{NewChip: NewChip})
		var all []int16
		for i := 0; i < 100; i++ {
			out, err := e.RunFrame()
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, out...)
		}
		return all
	}
	a, b := render(), render()
	if hashOf(a) != hashOf(b) {
		t.Error("two runs differ")
	}
	var sum float64
	for _, s := range a[8000:] {
		sum += float64(s) * float64(s)
	}
	if rms := math.Sqrt(sum / float64(len(a)-8000)); rms < 500 {
		t.Errorf("RMS %.0f: no music", rms)
	}
	checkGolden(t, "MUS tune, 6581 sinc, 100 frames", hashOf(a), goldenMUSHash)
}

const goldenMUSHash = "eddf94b233583c1ad343019c0c1527ac2314f6ae483c741c276f8ccc073ddf98"
