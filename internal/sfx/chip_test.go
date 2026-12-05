package sfx

import (
	"testing"

	"pagezero/internal/sid"
)

// recChip is a SID that records the writes and makes silence at the right
// rate.
type recChip struct {
	clock, rate float64
	frac        float64
	writes      []reg
	closed      bool
}

type reg struct{ R, V byte }

func (c *recChip) SetModel(sid.Model) error { return nil }
func (c *recChip) SetSampling(clock float64, _ sid.Resample, rate float64) error {
	c.clock, c.rate = clock, rate
	return nil
}
func (c *recChip) Reset()                 { c.writes = nil }
func (c *recChip) Write(r, v uint8)       { c.writes = append(c.writes, reg{r & 31, v}) }
func (c *recChip) Read(uint8) uint8       { return 0 }
func (c *recChip) Peek(uint8) uint8       { return 0 }
func (c *recChip) SetVoiceMute(int, bool) {}
func (c *recChip) VoiceMuted(int) bool    { return false }
func (c *recChip) EnableFilter(bool)      {}
func (c *recChip) SetScope(bool) error    { return nil }
func (c *recChip) ScopeTake(*[3][]int16)  {}
func (c *recChip) Close()                 { c.closed = true }
func (c *recChip) Clock(cycles int, dst []int16) ([]int16, error) {
	c.frac += float64(cycles) * c.rate / c.clock
	n := int(c.frac)
	c.frac -= float64(n)
	for i := 0; i < n; i++ {
		dst = append(dst, 0)
	}
	return dst, nil
}

// runTune plays a PSID file for frames frames in the engine on a recording
// chip and returns the writes made in each frame.
func runTune(t *testing.T, psid []byte, frames int) [][]reg {
	t.Helper()
	tune, err := sid.Parse(psid)
	if err != nil {
		t.Fatal(err)
	}
	rc := &recChip{}
	e, err := sid.NewEngine(tune, sid.Config{NewChip: func(sid.Model) (sid.Chip, error) { return rc, nil }})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	seen := len(rc.writes)
	out := make([][]reg, frames)
	for f := 0; f < frames; f++ {
		if _, err := e.RunFrame(); err != nil {
			t.Fatal(err)
		}
		out[f] = append([]reg(nil), rc.writes[seen:]...)
		seen = len(rc.writes)
	}
	return out
}

// expectFrames turns the rendered frames of an effect into the register
// writes the engine should see.
func expectFrames(e Effect, clock int) [][]reg {
	fr := Render(e, clock)
	out := make([][]reg, len(fr))
	for i, f := range fr {
		for _, w := range f.Writes {
			out[i] = append(out[i], reg{byte(w.Addr(e.Voice)), w.Val})
		}
	}
	return out
}

// checkRun compares what the engine saw with what Render says: the first
// frame with writes is effect frame 0, every following frame matches, and
// nothing is written after the effect.
func checkRun(t *testing.T, who string, got [][]reg, want [][]reg) {
	t.Helper()
	first := -1
	for i, g := range got {
		if len(g) > 0 {
			first = i
			break
		}
	}
	if first < 0 {
		t.Fatalf("%s: the player wrote nothing", who)
	}
	for k := range want {
		if first+k >= len(got) {
			t.Fatalf("%s: the run is too short", who)
		}
		g := got[first+k]
		if len(g) != len(want[k]) {
			t.Fatalf("%s: effect frame %d: %v, want %v", who, k, g, want[k])
		}
		for i := range g {
			if g[i] != want[k][i] {
				t.Fatalf("%s: effect frame %d: %v, want %v", who, k, g, want[k])
			}
		}
	}
	for i := first + len(want); i < len(got); i++ {
		if len(got[i]) != 0 {
			t.Fatalf("%s: writes after the effect, in frame %d: %v", who, i, got[i])
		}
	}
}

var _ = testing.Short
