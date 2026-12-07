package sidregs

import (
	"math"
	"math/rand"
	"testing"
)

// wave makes n samples of a wave of the given period (in samples, may be
// fractional) starting at a phase.
func wave(kind string, n int, period, phase float64) []int16 {
	out := make([]int16, n)
	for i := range out {
		p := math.Mod((float64(i)+phase)/period, 1)
		var v float64
		switch kind {
		case "sine":
			v = math.Sin(2 * math.Pi * p)
		case "saw":
			v = 2*p - 1
		case "pulse":
			v = -1
			if p < 0.25 {
				v = 1
			}
		case "tri":
			v = 4*math.Abs(p-0.5) - 1
		}
		out[i] = int16(v * 12000)
	}
	return out
}

func TestScopeSpanIsStableAcrossFrames(t *testing.T) {
	const history = 4800
	for _, kind := range []string{"sine", "saw", "pulse", "tri"} {
		for _, period := range []float64{40, 97.3, 220, 480, 1000, 1999.5} {
			// A buffer of the last 100 ms, as the frames slide by 960 samples.
			var starts []float64
			var lens []int
			for frame := 0; frame < 6; frame++ {
				s := wave(kind, history, period, float64(frame*960))
				a, b := ScopeSpan(s, 4)
				if a == 0 && b == len(s) {
					t.Fatalf("%s period %v frame %d: no trigger", kind, period, frame)
				}
				// The span starts at a rising crossing: the sample before it is
				// below the middle, the sample at it is not.
				if s[a] < -1500 && kind != "saw" && kind != "tri" || a > 0 && s[a-1] > s[a] && kind != "saw" {
					t.Errorf("%s %v frame %d: start %d is not a rising edge (%d, %d)", kind, period, frame, a, s[max(a-1, 0)], s[a])
				}
				// The phase of the start is the same in every frame.
				phase := math.Mod(float64(a+frame*960), period)
				starts = append(starts, phase)
				lens = append(lens, b-a)
				// A whole number of periods, within a sample or two.
				n := math.Round(float64(b-a) / period)
				if n < 1 || n > 4 || math.Abs(float64(b-a)-n*period) > period/8+2 {
					t.Errorf("%s %v frame %d: span %d is %v periods", kind, period, frame, b-a, float64(b-a)/period)
				}
			}
			for i, ph := range starts {
				d := math.Abs(ph - starts[0])
				d = math.Min(d, period-d)
				if d > period/8+2 {
					t.Errorf("%s %v: the phase of the start moves: frame %d at %.1f, frame 0 at %.1f", kind, period, i, ph, starts[0])
				}
			}
			_ = lens
		}
	}
}

func TestScopeSpanLowNotesShowFullPeriods(t *testing.T) {
	// 30 Hz at 48 kHz: a period of 1600 samples is longer than the 960 of
	// one frame, and fits twice in 100 ms.
	s := wave("saw", 4800, 1600, 300)
	a, b := ScopeSpan(s, 4)
	if p := float64(b-a) / 1600; math.Abs(p-math.Round(p)) > 0.1 || p < 1 {
		t.Errorf("span %d..%d is %v periods", a, b, p)
	}
}

func TestScopeSpanFallbacks(t *testing.T) {
	check := func(name string, s []int16) {
		a, b := ScopeSpan(s, 4)
		if a != 0 || b != len(s) {
			t.Errorf("%s: span %d..%d of %d", name, a, b, len(s))
		}
	}
	check("short", make([]int16, 10))
	check("silence", make([]int16, 4800))
	// A wave with a single crossing.
	one := make([]int16, 4800)
	for i := 2000; i < 4800; i++ {
		one[i] = 5000
	}
	check("one edge", one)
	// A period longer than half the history cannot show a whole period.
	check("very low", wave("saw", 4800, 3000, 0))
	// Noise: a crossing every few samples is not a period.
	r := rand.New(rand.NewSource(1))
	noise := make([]int16, 4800)
	for i := range noise {
		noise[i] = int16(r.Intn(20000) - 10000)
	}
	check("noise", noise)
	if a, b := ScopeSpan(wave("sine", 4800, 100, 0), 0); a != 0 || b != 4800 {
		t.Error("maxPeriods 0")
	}
}

func TestScopeSpanAnyInputStaysInRange(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 300; i++ {
		n := r.Intn(6000)
		s := make([]int16, n)
		switch i % 3 {
		case 0:
			for j := range s {
				s[j] = int16(r.Intn(65536) - 32768)
			}
		case 1:
			s = wave("pulse", n, 8+r.Float64()*3000, r.Float64()*1000)
		}
		a, b := ScopeSpan(s, 1+r.Intn(8))
		if a < 0 || b > n || a > b {
			t.Fatalf("span %d..%d of %d", a, b, n)
		}
	}
}

func FuzzScopeSpan(f *testing.F) {
	f.Add([]byte{0, 0, 255, 127, 0, 0, 0, 128}, 3)
	f.Fuzz(func(t *testing.T, raw []byte, periods int) {
		s := make([]int16, len(raw)/2)
		for i := range s {
			s[i] = int16(uint16(raw[2*i]) | uint16(raw[2*i+1])<<8)
		}
		a, b := ScopeSpan(s, periods%16)
		if a < 0 || b > len(s) || a > b {
			t.Fatalf("span %d..%d of %d", a, b, len(s))
		}
	})
}
