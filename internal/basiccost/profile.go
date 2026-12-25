package basiccost

import (
	"math"
	"sort"
	"sync"
	"time"
)

// Where a measured profile comes from.
const (
	SourceBuiltin = "builtin" // the built-in emulator: every cycle, exact
	SourceVICE    = "vice"    // VICE: samples of CURLIN, approximate
)

// Stat is the measured cost of one BASIC line.
type Stat struct {
	Line int `json:"basic_line"`
	// Cycles are the CPU cycles spent while the interpreter was on the line,
	// ROM routines and interrupts included (exact profiles only).
	Cycles uint64 `json:"cycles,omitempty"`
	// Count is how often the line was started from its beginning (RUN,
	// GOTO, GOSUB, THEN or the line before ending); NEXT and RETURN going
	// on in the middle of a line do not count. Exact profiles only.
	Count uint64 `json:"count,omitempty"`
	// Samples is how many samples found the line (approximate profiles).
	Samples uint64 `json:"samples,omitempty"`
	// Percent is the line's share of the time spent in program lines.
	Percent float64 `json:"percent"`
}

// Profile is a measured run.
type Profile struct {
	Source      string `json:"source"`
	Approximate bool   `json:"approximate"`
	// Total is the cycles (exact) or the samples (approximate) spent in
	// program lines; Direct those in direct mode (CURLIN $FFxx: READY,
	// typing, LOAD), which are not counted in the lines.
	Total  uint64 `json:"total"`
	Direct uint64 `json:"direct"`
	// Elapsed is the cycles the run took (exact profiles).
	Elapsed uint64 `json:"elapsed_cycles,omitempty"`
	Stats   []Stat `json:"lines"` // by line number

	max uint64 // the largest weight of a line, for the heat
}

// weight is what the share of a line is counted in.
func (p *Profile) weight(s Stat) uint64 {
	if p.Approximate {
		return s.Samples
	}
	return s.Cycles
}

// finish sorts the lines, drops empty ones and works out the shares.
func (p *Profile) finish() {
	out := p.Stats[:0]
	for _, s := range p.Stats {
		if p.weight(s) > 0 || s.Count > 0 {
			out = append(out, s)
		}
	}
	p.Stats = out
	sort.Slice(p.Stats, func(i, j int) bool { return p.Stats[i].Line < p.Stats[j].Line })
	p.Total, p.max = 0, 0
	for _, s := range p.Stats {
		p.Total += p.weight(s)
		p.max = max(p.max, p.weight(s))
	}
	for i := range p.Stats {
		if p.Total > 0 {
			p.Stats[i].Percent = math.Round(float64(p.weight(p.Stats[i]))*10000/float64(p.Total)) / 100
		}
	}
}

// Stat returns the measured cost of a BASIC line.
func (p *Profile) Stat(line int) (Stat, bool) {
	if p == nil {
		return Stat{}, false
	}
	i := sort.Search(len(p.Stats), func(k int) bool { return p.Stats[k].Line >= line })
	if i < len(p.Stats) && p.Stats[i].Line == line {
		return p.Stats[i], true
	}
	return Stat{}, false
}

// Heat is how hot a BASIC line is, 0 to 1: the square root of its share of
// the hottest line, as the profiler's heat map of machine code.
func (p *Profile) Heat(line int) float32 {
	s, ok := p.Stat(line)
	if !ok || p.max == 0 {
		return 0
	}
	return float32(math.Sqrt(float64(p.weight(s)) / float64(p.max)))
}

// Weight is what Heat and Percent count for a line: its cycles, or its
// samples in an approximate profile.
func (p *Profile) Weight(s Stat) uint64 { return p.weight(s) }

// FromCounts makes an exact profile from cycles and starts per line number:
// the arrays are indexed by the value of CURLIN and cover every program line
// ($0000-$FEFF); direct is the cycles in direct mode, elapsed the cycles of
// the run.
func FromCounts(cycles []uint64, counts []uint64, direct, elapsed uint64) *Profile {
	p := &Profile{Source: SourceBuiltin, Direct: direct, Elapsed: elapsed}
	n := min(len(cycles), 0xFF00)
	for i := 0; i < n; i++ {
		var c uint64
		if i < len(counts) {
			c = counts[i]
		}
		if cycles[i] != 0 || c != 0 {
			p.Stats = append(p.Stats, Stat{Line: i, Cycles: cycles[i], Count: c})
		}
	}
	p.finish()
	return p
}

// SortKey is a column of the hot lines.
type SortKey uint8

const (
	ByWeight SortKey = iota // cycles or samples
	ByLine
	ByCount
)

// Sorted returns the lines in a new slice, sorted by key; ties go by line
// number.
func (p *Profile) Sorted(key SortKey, desc bool) []Stat {
	if p == nil {
		return nil
	}
	out := append([]Stat(nil), p.Stats...)
	less := func(a, b Stat) bool {
		switch key {
		case ByWeight:
			if wa, wb := p.weight(a), p.weight(b); wa != wb {
				return wa < wb != desc
			}
		case ByCount:
			if a.Count != b.Count {
				return a.Count < b.Count != desc
			}
		case ByLine:
			return a.Line < b.Line != desc
		}
		return a.Line < b.Line
	}
	sort.SliceStable(out, func(i, j int) bool { return less(out[i], out[j]) })
	return out
}

// Top returns at most n of the hottest lines, hottest first; n <= 0 is all.
func (p *Profile) Top(n int) []Stat {
	out := p.Sorted(ByWeight, true)
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// Measured is the measured cost of a source line: the sum over the BASIC
// lines it goes into. A BASIC line that holds several source lines is
// measured as a whole (the interpreter only tells the line), so each of
// them gets the whole line's numbers; Cell.Shared says so. count is the
// starts of its first BASIC line.
func (st *Static) Measured(p *Profile, file string, line int) (s Stat, heat float32, ok bool) {
	c := st.Cell(file, line)
	if !c.OK || p == nil {
		return Stat{}, 0, false
	}
	for i := c.from; i <= c.to && int(i) < len(st.Lines); i++ {
		ls, hit := p.Stat(st.Lines[i].Number)
		if !hit {
			continue
		}
		if !ok {
			s.Line, s.Count = ls.Line, ls.Count
		}
		ok = true
		s.Cycles += ls.Cycles
		s.Samples += ls.Samples
		s.Percent += ls.Percent
		heat = max(heat, p.Heat(ls.Line))
	}
	return s, heat, ok
}

// Sampler builds an approximate profile from samples of CURLIN ($39/$3A),
// for an emulator that can only be looked at from outside (VICE). It is
// safe for concurrent use.
type Sampler struct {
	mu     sync.Mutex
	counts map[int]uint64
	direct uint64
	n      uint64
}

// NewSampler returns an empty Sampler.
func NewSampler() *Sampler { return &Sampler{counts: map[int]uint64{}} }

// maxSampledLines bounds the distinct lines a Sampler keeps.
const maxSampledLines = 0xFF00

// Add counts one sample of CURLIN: lo and hi are $39 and $3A.
func (s *Sampler) Add(lo, hi byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	if hi == 0xFF {
		s.direct++
		return
	}
	line := int(lo) | int(hi)<<8
	if _, ok := s.counts[line]; ok || len(s.counts) < maxSampledLines {
		s.counts[line]++
	}
}

// Samples is how many samples were taken.
func (s *Sampler) Samples() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

// Profile returns the profile of the samples so far.
func (s *Sampler) Profile() *Profile {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &Profile{Source: SourceVICE, Approximate: true, Direct: s.direct}
	p.Stats = make([]Stat, 0, len(s.counts))
	for l, n := range s.counts {
		p.Stats = append(p.Stats, Stat{Line: l, Samples: n})
	}
	p.finish()
	return p
}

// SampleEvery is the pause between two samples of a running VICE. VICE
// answers the monitor between frames, so a faster rate would only sample
// the same frame start again.
const SampleEvery = 20 * time.Millisecond

// Run samples with read until done is closed: read returns $39 and $3A of the
// running machine; ok false skips the sample (the program is stopped). A
// read error ends the run and is returned.
func (s *Sampler) Run(done <-chan struct{}, every time.Duration, read func() (lo, hi byte, ok bool, err error)) error {
	if every <= 0 {
		every = SampleEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-done:
			return nil
		case <-t.C:
		}
		lo, hi, ok, err := read()
		if err != nil {
			return err
		}
		if ok {
			s.Add(lo, hi)
		}
	}
}
