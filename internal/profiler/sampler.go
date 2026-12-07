package profiler

import "sort"

// Sampler builds a profile from windows of the CPU history, for a VICE that
// has no "prof" command. Inside a window every cycle is exact, but the
// windows cover only the moments the emulator was stopped to read them, so
// the result is a statistical sample of the run: the hottest routines come
// out right, the totals are only a share of the run.
//
// Successive windows may overlap (the CPU did not run far between two reads);
// the overlap is counted once.
type Sampler struct {
	by      map[uint16]*InstrStat
	total   uint64
	windows int
	last    uint64 // the clock of the instruction that ended the previous window; it has no length yet
	have    bool
}

// NewSampler returns an empty sampler.
func NewSampler() *Sampler { return &Sampler{by: map[uint16]*InstrStat{}} }

// Add adds a window (oldest first). The last instruction of a window has no
// known length, so it is left for the next window to count if that starts
// at it.
func (s *Sampler) Add(entries []Entry) {
	if len(entries) < 2 {
		return
	}
	start := 0
	if s.have {
		for start < len(entries) && entries[start].Clock < s.last {
			start++
		}
	}
	for i := start; i+1 < len(entries); i++ {
		dur := entries[i+1].Clock - entries[i].Clock
		if dur == 0 || dur > 1<<16 {
			continue
		}
		in := s.by[entries[i].PC]
		if in == nil {
			if len(s.by) >= 1<<16 {
				continue
			}
			in = &InstrStat{Addr: entries[i].PC}
			s.by[entries[i].PC] = in
		}
		in.Cycles += dur
		in.Count++
		s.total += dur
	}
	s.last, s.have = entries[len(entries)-1].Clock, true
	s.windows++
}

// Windows is the number of windows added.
func (s *Sampler) Windows() int { return s.windows }

// Profile returns what was sampled so far.
func (s *Sampler) Profile() *Profile {
	p := &Profile{Total: s.total, Sampled: true, Windows: s.windows}
	for _, in := range s.by {
		p.Instrs = append(p.Instrs, *in)
	}
	sort.Slice(p.Instrs, func(i, j int) bool { return p.Instrs[i].Addr < p.Instrs[j].Addr })
	return p
}
