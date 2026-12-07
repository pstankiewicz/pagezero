package sfx

import (
	"errors"
	"strings"
	"testing"
)

func laser() Effect {
	e := New("laser")
	e.Voice, e.Note, e.Length, e.Gate = 3, 60, 20, 8
	e.Wave = []WaveStep{{0, Pulse}, {10, Noise}}
	e.A, e.D, e.S, e.R = 0, 9, 4, 5
	e.Pulse = PulseMod{Width: 2048, Speed: 300, Min: 1000, Max: 3000}
	e.Filter = FilterMod{On: true, Mode: LP | BP, Resonance: 9, Cutoff: 600, Speed: 40}
	e.Arp, e.ArpSpeed = []int{0, 4, 7}, 2
	e.Slide = -30
	return e
}

func boom() Effect {
	e := New("boom")
	e.Voice, e.Note, e.Length, e.Gate = 1, 24, 30, 5
	e.Wave = []WaveStep{{0, Noise}}
	e.A, e.D, e.S, e.R = 0, 11, 0, 11
	e.Volume = 12
	return e
}

func blip() Effect {
	e := New("blip")
	e.Voice, e.Note, e.Length, e.Gate = 2, 72, 6, 2
	e.Wave = []WaveStep{{0, Tri | Ring}}
	e.Slide = 200
	return e
}

func bank() *Bank { return &Bank{Effects: []Effect{laser(), boom(), blip()}} }

func TestRenderFirstFrameWritesEverything(t *testing.T) {
	fr := Render(boom(), ClockPAL)
	if len(fr) != 30 {
		t.Fatalf("%d frames", len(fr))
	}
	// Voice 1: all seven registers; the volume register, as Volume is set.
	got := map[byte]byte{}
	for _, w := range fr[0].Writes {
		got[w.Reg] = w.Val
	}
	for _, r := range []byte{RegFreqLo, RegFreqHi, RegPWLo, RegPWHi, RegAD, RegSR, RegCtl, RegMode} {
		if _, ok := got[r]; !ok {
			t.Errorf("register code %#x not written in frame 0", r)
		}
	}
	if got[RegAD] != 0x0B || got[RegSR] != 0x0B || got[RegCtl] != Noise|Gate || got[RegMode] != 12 {
		t.Errorf("%v", got)
	}
	// The control register is last of the voice's writes; the gate drops at frame 5.
	if last := fr[0].Writes[len(fr[0].Writes)-2]; last.Reg != RegCtl {
		t.Errorf("control is not the last voice write: %v", fr[0].Writes)
	}
	if len(fr[1].Writes) != 0 {
		t.Errorf("a constant effect wrote again in frame 1: %v", fr[1].Writes)
	}
	if len(fr[5].Writes) != 1 || fr[5].Writes[0] != (Write{RegCtl, Noise}) {
		t.Errorf("gate off: %v", fr[5].Writes)
	}
}

func TestRenderModulation(t *testing.T) {
	e := laser()
	fr := Render(e, ClockPAL)
	// Arpeggio: 0, +4, +7 semitones, two frames each; the slide is -30 a frame.
	for n, off := range []int{0, 0, 4, 4, 7, 7, 0} {
		want := NoteFreq(60+off, ClockPAL) - 30*n
		if fr[n].Freq != want {
			t.Errorf("frame %d: freq %d, want %d", n, fr[n].Freq, want)
		}
	}
	// Pulse: 2048, then +300 a frame, bouncing at 3000.
	want := []int{2048, 2348, 2648, 2948, 3000, 2700, 2400, 2100, 1800}
	for n, w := range want {
		if fr[n].Pulse != w {
			t.Errorf("frame %d: pulse %d, want %d", n, fr[n].Pulse, w)
		}
	}
	// The pulse stays inside its limits for the whole effect.
	for n, f := range fr {
		if f.Pulse < 1000 || f.Pulse > 3000 {
			t.Errorf("frame %d: pulse %d outside 1000..3000", n, f.Pulse)
		}
	}
	// Filter cutoff moves by 40 a frame.
	if fr[0].Cutoff != 600 || fr[5].Cutoff != 800 {
		t.Errorf("cutoff %d, %d", fr[0].Cutoff, fr[5].Cutoff)
	}
	// Waveform change at frame 10.
	if fr[9].Ctl&Pulse == 0 || fr[10].Ctl&Noise == 0 || fr[10].Ctl&Pulse != 0 {
		t.Errorf("control %#x then %#x", fr[9].Ctl, fr[10].Ctl)
	}
	if fr[7].Ctl&Gate == 0 || fr[8].Ctl&Gate != 0 {
		t.Errorf("gate: %#x %#x", fr[7].Ctl, fr[8].Ctl)
	}
	// Route and resonance: voice 3 is bit 2.
	for _, w := range fr[0].Writes {
		if w.Reg == RegRes && w.Val != 9<<4|4 {
			t.Errorf("resonance register %#x", w.Val)
		}
		if w.Reg == RegMode && w.Val != 3<<4|15 {
			t.Errorf("mode register %#x", w.Val)
		}
	}
}

func TestRenderClampsBadInput(t *testing.T) {
	e := Effect{Name: "x", Voice: 9, Note: 500, Length: 9999, Gate: -3, Slide: 1 << 20, Pulse: PulseMod{Width: -5, Speed: 1 << 20, Min: 9, Max: 2}}
	fr := Render(e, 0)
	if len(fr) != MaxFrames {
		t.Fatalf("%d frames", len(fr))
	}
	for n, f := range fr {
		if f.Freq < 0 || f.Freq > 65535 || f.Pulse < 0 || f.Pulse > 4095 {
			t.Fatalf("frame %d out of range: %+v", n, f)
		}
	}
	// NoteFreq reference points: A-4 is 440 Hz.
	if got := NoteFreq(57, ClockPAL); got != 7493 {
		t.Errorf("A-4 = %d", got)
	}
	if NoteFreq(0, ClockPAL) >= NoteFreq(1, ClockPAL) || NoteFreq(127, ClockPAL) != 65535 {
		t.Error("note table is not increasing or not clamped")
	}
	if NoteName(57) != "A-4" || NoteName(61) != "C#5" {
		t.Errorf("%s %s", NoteName(57), NoteName(61))
	}
}

func TestValidate(t *testing.T) {
	e := laser()
	if p := e.Validate(); len(p) != 0 {
		t.Fatalf("%v", p)
	}
	for name, mod := range map[string]func(*Effect){
		"voice":    func(e *Effect) { e.Voice = 4 },
		"name":     func(e *Effect) { e.Name = "Bad Name" },
		"length":   func(e *Effect) { e.Length = 256 },
		"gate":     func(e *Effect) { e.Gate = e.Length + 1 },
		"adsr":     func(e *Effect) { e.S = 16 },
		"wave":     func(e *Effect) { e.Wave[1].Frame = 99 },
		"wave0":    func(e *Effect) { e.Wave[0].Frame = 1 },
		"gatebit":  func(e *Effect) { e.Wave[0].Bits |= Gate },
		"arp":      func(e *Effect) { e.Arp = make([]int, 9) },
		"arpspeed": func(e *Effect) { e.ArpSpeed = 0 },
		"pulse":    func(e *Effect) { e.Pulse.Min, e.Pulse.Max = 5, 4 },
	} {
		c := laser()
		mod(&c)
		if len(c.Validate()) == 0 {
			t.Errorf("%s: not rejected", name)
		}
		c.Clamp()
		if name == "name" {
			continue // a name is the user's to fix; Clamp leaves it
		}
		if p := c.Validate(); len(p) != 0 {
			t.Errorf("%s: still invalid after Clamp: %v", name, p)
		}
	}
}

func TestFileRoundTrip(t *testing.T) {
	b := bank()
	text := Format(b)
	if !strings.HasPrefix(text, "format = \"pagezero-sfx 1\"\n") {
		t.Fatalf("%s", text)
	}
	got, err := Parse([]byte(text))
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	if Format(got) != text {
		t.Errorf("not stable:\n%s\n%s", text, Format(got))
	}
	for i := range b.Effects {
		a, c := Render(b.Effects[i], ClockPAL), Render(got.Effects[i], ClockPAL)
		if len(a) != len(c) {
			t.Fatal("length differs")
		}
		for n := range a {
			if len(a[n].Writes) != len(c[n].Writes) {
				t.Fatalf("effect %d frame %d differs", i, n)
			}
		}
	}
	// CRLF files read the same.
	crlf := strings.ReplaceAll(text, "\n", "\r\n")
	if g, err := Parse([]byte(crlf)); err != nil || Format(g) != text {
		t.Errorf("CRLF: %v", err)
	}
}

func TestParseDefaultsAndErrors(t *testing.T) {
	min := "format = \"pagezero-sfx 1\"\n[[effect]]\nname = \"a\"\n"
	b, err := Parse([]byte(min))
	if err != nil {
		t.Fatal(err)
	}
	if e := b.Effects[0]; e.Voice != 3 || e.Length != 16 || e.Wave[0].Bits != Pulse {
		t.Errorf("%+v", e)
	}
	bad := map[string]string{
		"no format":   "[[effect]]\nname = \"a\"\n",
		"old format":  "format = \"pagezero-sfx 0\"\n",
		"unknown key": min + "exe = \"/bin/sh\"\n",
		"bad wave":    min + "waveform = \"banana\"\n",
		"range":       min + "voice = 7\n",
		"dup":         min + "[[effect]]\nname = \"a\"\n",
		"name":        "format = \"pagezero-sfx 1\"\n[[effect]]\nname = \"A b\"\n",
		"syntax":      "format = \n",
		"adsr":        min + "adsr = [1, 2]\n",
		"filter":      min + "filter = { mode = \"xx\" }\n",
	}
	for name, text := range bad {
		_, err := Parse([]byte(text))
		var pe *ParseError
		if !errors.As(err, &pe) || len(pe.Problems) == 0 {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, p := range pe.Problems {
			if p.Key == "" || p.Message == "" {
				t.Errorf("%s: problem without key or message: %+v", name, p)
			}
		}
	}
	// Caps.
	var sb strings.Builder
	sb.WriteString("format = \"pagezero-sfx 1\"\n")
	for i := 0; i <= MaxEffects; i++ {
		sb.WriteString("[[effect]]\nname = \"e")
		sb.WriteString(strings.Repeat("a", i%10))
		sb.WriteString(strings.Repeat("b", i/10))
		sb.WriteString("\"\n")
	}
	if _, err := Parse([]byte(sb.String())); err == nil {
		t.Error("too many effects accepted")
	}
	if _, err := Parse([]byte(strings.Repeat("#", MaxFileSize+1))); err == nil {
		t.Error("a huge file was accepted")
	}
}

func TestStreamLayout(t *testing.T) {
	e := blip()
	st := Stream(e, ClockPAL)
	if st[0] != 6 || st[1] != 1 {
		t.Fatalf("header %v", st[:2])
	}
	// Walk the records: they must end exactly at the end of the stream.
	p := 2
	for f := 0; f < 6; f++ {
		n := int(st[p])
		p += 1 + 2*n
	}
	if p != len(st) {
		t.Errorf("records end at %d, stream is %d bytes", p, len(st))
	}
}

func TestExportShapes(t *testing.T) {
	b := bank()
	for _, tg := range Targets() {
		out, err := Export(b, Options{Target: tg, Org: 0xC000, AutoPlay: 0})
		if err != nil {
			t.Fatalf("%s: %v", tg, err)
		}
		if len(out) == 0 || strings.Contains(out, "\r") {
			t.Errorf("%s: odd output", tg)
		}
		for _, e := range b.Effects {
			if !strings.Contains(out, strings.ToUpper(e.Name)) && tg != TargetBASIC {
				t.Errorf("%s: no constant for %s", tg, e.Name)
			}
		}
	}
	if _, err := Export(&Bank{}, Options{Target: TargetACME}); !errors.Is(err, ErrNoEffects) {
		t.Errorf("empty: %v", err)
	}
	if _, err := Export(b, Options{Target: "cobol"}); err == nil {
		t.Error("unknown target accepted")
	}
	bad := bank()
	bad.Effects[0].Voice = 0
	if _, err := Export(bad, Options{Target: TargetACME}); err == nil {
		t.Error("an invalid effect was exported")
	}
	dup := &Bank{Effects: []Effect{blip(), blip()}}
	if _, err := Export(dup, Options{Target: TargetACME}); err == nil {
		t.Error("duplicate names exported")
	}
	// BASIC: lines are numbered and within the 80 column limit of a line.
	out, _ := Export(b, Options{Target: TargetBASIC, AutoPlay: -1})
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if len(l) > 80 || l[0] < '0' || l[0] > '9' {
			t.Errorf("bad BASIC line %q", l)
		}
	}
	big := &Bank{}
	for i := 0; i < 40; i++ {
		e := boom()
		e.Name = "e" + strings.Repeat("a", i%7) + strings.Repeat("b", i/7)
		e.Arp, e.ArpSpeed, e.Length, e.Gate, e.Slide = []int{0, 5}, 1, 255, 100, 7
		big.Effects = append(big.Effects, e)
	}
	if _, err := Export(big, Options{Target: TargetBASIC}); !errors.Is(err, ErrBASICSize) {
		t.Errorf("big BASIC: %v", err)
	}
}
