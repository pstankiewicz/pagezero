package sid

import (
	"bytes"
	"math"
	"testing"
)

// toneTune sets up voice 1 (pulse, about 440 Hz on PAL) in init; play
// sweeps the pulse width a little each frame so the writes keep coming.
func toneTune() sidFile {
	init := cat(
		lda(0x0F), sta(0xD418), lda(0), sta(0x1100),
		lda(0x45), sta(0xD400), lda(0x1D), sta(0xD401),
		lda(0x00), sta(0xD402), lda(0x08), sta(0xD403),
		lda(0x00), sta(0xD405), lda(0xF0), sta(0xD406),
		lda(0x41), sta(0xD404),
		rts(),
	)
	play := uint16(0x1000 + len(init))
	code := cat(init, inc(0x1100), ldaAbs(0x1100), sta(0xD403), rts())
	return sidFile{load: 0x1000, init: 0x1000, play: play, data: code}
}

func renderTune(t *testing.T, f sidFile, cfg Config, frames int, mute bool) []int16 {
	t.Helper()
	e, err := NewEngine(mustParse(t, f), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if mute {
		e.SetVoiceMute(0, 0, true)
	}
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	var all []int16
	for i := 0; i < frames; i++ {
		out, err := e.RunFrame()
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, out...)
	}
	return all
}

func TestEngineWithReSIDfp(t *testing.T) {
	needChip(t)
	a := renderTune(t, toneTune(), Config{}, 50, false)
	b := renderTune(t, toneTune(), Config{}, 50, false)
	if hashOf(a) != hashOf(b) {
		t.Error("two runs of the same tune differ")
	}
	// The RMS of the second half without its mean: the click of the volume
	// write in init decays slowly through the external filter, from the
	// level the chip settled at after its reset (chipSettle), and leaves a
	// small offset.
	rms := func(s []int16) float64 {
		s = s[len(s)/2:]
		var mean float64
		for _, v := range s {
			mean += float64(v)
		}
		mean /= float64(len(s))
		var sum float64
		for _, v := range s {
			sum += (float64(v) - mean) * (float64(v) - mean)
		}
		return math.Sqrt(sum / float64(len(s)))
	}
	m := renderTune(t, toneTune(), Config{}, 50, true)
	if rms(a) < 1000 || rms(m) > rms(a)/10 {
		t.Errorf("RMS %.0f playing, %.0f muted", rms(a), rms(m))
	}
	if len(a) < 47860 || len(a) > 47900 {
		t.Errorf("%d samples in 50 frames", len(a))
	}
	// The 8580 sounds different.
	c := renderTune(t, toneTune(), Config{Model: Force8580}, 50, false)
	if hashOf(c) == hashOf(a) {
		t.Error("6581 and 8580 gave the same audio")
	}
	checkGolden(t, "engine, tone tune, 6581 sinc, 50 frames", hashOf(a), goldenEngineHash)
}

// A tune that programs the same voice on two chips mixes to a signal about
// twice as loud as one chip, without clipping.
func TestEngineMixesTwoChips(t *testing.T) {
	needChip(t)
	voice := func(base uint16) []byte {
		return cat(
			lda(0x0F), sta(base+0x18),
			lda(0x45), sta(base), lda(0x1D), sta(base+1),
			lda(0x00), sta(base+5), lda(0xF0), sta(base+6),
			lda(0x21), sta(base+4),
		)
	}
	one := sidFile{load: 0x1000, init: 0x1000, play: 0x1000 + 0x40, data: cat(voice(0xD400), rts())}
	two := sidFile{version: 4, second: 0x42, load: 0x1000, init: 0x1000, play: 0x1000 + 0x40, data: cat(voice(0xD400), voice(0xD420), rts())}
	one.data = append(one.data, bytes.Repeat([]byte{0x60}, 0x50)...)
	two.data = append(two.data, bytes.Repeat([]byte{0x60}, 0x50)...)
	peak := func(s []int16) int {
		p := 0
		for _, v := range s[4800:] {
			if a := int(v); a > p {
				p = a
			} else if -a > p {
				p = -a
			}
		}
		return p
	}
	a := renderTune(t, one, Config{}, 20, false)
	b := renderTune(t, two, Config{}, 20, false)
	if len(a) != len(b) {
		t.Fatalf("%d and %d samples", len(a), len(b))
	}
	pa, pb := peak(a), peak(b)
	if pb < pa*3/2 || pb > pa*5/2 || pb >= 32767 {
		t.Errorf("peaks %d (one chip) and %d (two chips)", pa, pb)
	}
}
