package profiler

import (
	"errors"
	"fmt"
	"sort"

	"pagezero/internal/m6502"
	"pagezero/internal/machine"
)

// The raster timeline. The CPU history of VICE gives the cycle counter at
// the start of every instruction. The counter and the video beam run on one
// clock, so a cycle c is on raster line ((c - phase) mod frame) / cyclesPerLine
// of the frame ((c - phase) / frame): no sampling of the raster register is
// needed and every cycle of the history is placed exactly, including the
// cycles the VIC takes from the CPU (they are part of the instruction that
// waited). Measured with VICE 3.10 (x64sc, PAL), the phase is 0: the counter
// is a multiple of 19656 at the start of a frame.
//
// The phase is checked against the raster registers read at the stop. The
// stop is where the next instruction starts, which is the clock of the last
// history entry plus the cycles of that entry; the cycle count of an
// instruction is its base count, so the estimate is off by at most two.
// Within phaseSnap of the registers the phase is taken as exactly 0.

// Limits of a capture.
const (
	// MaxFrames is the most frames a timeline keeps.
	MaxFrames = 64
	phaseSnap = 8
)

// ErrNoHistory is returned for a capture with fewer than two instructions.
var ErrNoHistory = errors.New("profiler: not enough CPU history")

// Entry is one instruction of the CPU history.
type Entry struct {
	PC     uint16
	Clock  uint64 // cycle counter at the start of the instruction
	Opcode byte
}

// Stop is where the CPU stood when the history was read: the raster position
// from the registers, when the machine reports it.
type Stop struct {
	Line, Cycle int
	HasRaster   bool
}

// Share is the cycles a routine ran on one raster line.
type Share struct {
	Routine int // index in [Timeline.Routines]
	Cycles  int
}

// Frame is one video frame found in a capture.
type Frame struct {
	Capture  int // which capture it came from
	Index    uint64
	Covered  int  // cycles of the frame the capture has
	Complete bool // the capture covers the whole frame
	// Lines holds, for every raster line, the routines that ran on it,
	// most cycles first.
	Lines [][]Share
}

// Span is a run of consecutive raster lines that one routine mostly occupies.
type Span struct {
	Routine     int
	First, Last int // raster lines, inclusive
	Cycles      int // cycles of the routine inside the span
}

// Timeline holds the frames of one or more captures.
type Timeline struct {
	Timing   machine.Timing
	Routines []Routine
	Frames   []Frame
	Captures int
	// Calibrated is false when the registers did not agree with the counter
	// and the phase had to be taken from them (the placement then is exact
	// to about two cycles instead of to the cycle).
	Calibrated bool
	// Phase is the offset applied to the cycle counter, in cycles.
	Phase int

	index map[routineKey]int
}

type routineKey struct {
	name string
	addr uint16
}

// NewTimeline returns an empty timeline for a video timing.
func NewTimeline(t machine.Timing) *Timeline {
	return &Timeline{Timing: t, Calibrated: true, index: map[routineKey]int{}}
}

func (t *Timeline) frameCycles() int { return t.Timing.CyclesPerLine * t.Timing.Lines }

// outsideRoutine names code that is not in the project by where it lies.
func outsideRoutine(pc uint16) Routine {
	switch {
	case pc >= 0xE000:
		return Routine{Name: "KERNAL", Addr: 0xE000}
	case pc >= 0xA000 && pc < 0xC000:
		return Routine{Name: "BASIC", Addr: 0xA000}
	case pc >= 0xD000 && pc < 0xE000:
		return Routine{Name: "I/O", Addr: 0xD000}
	}
	return Routine{Name: fmt.Sprintf("$%02X00", pc>>8), Addr: pc &^ 0xFF}
}

func (t *Timeline) routineIndex(r Routine) int {
	k := routineKey{r.Name, r.Addr}
	if i, ok := t.index[k]; ok {
		return i
	}
	t.Routines = append(t.Routines, r)
	t.index[k] = len(t.Routines) - 1
	return len(t.Routines) - 1
}

// Add places one capture of the CPU history (oldest first) on the raster
// lines and adds its frames. It returns the number of frames added.
func (t *Timeline) Add(entries []Entry, stop Stop, src Source) (int, error) {
	f := t.frameCycles()
	if f <= 0 || t.Timing.CyclesPerLine <= 0 {
		return 0, errors.New("profiler: no video timing")
	}
	if len(entries) < 2 {
		return 0, ErrNoHistory
	}
	for i := 1; i < len(entries); i++ {
		if entries[i].Clock < entries[i-1].Clock {
			return 0, errors.New("profiler: the CPU history goes backwards")
		}
	}
	last := entries[len(entries)-1]
	lastLen := int(m6502.Lookup(last.Opcode).Cycles)
	if lastLen < 2 {
		lastLen = 2
	}
	phase := 0
	calibrated := true
	if stop.HasRaster {
		estStop := int64((last.Clock + uint64(lastLen)) % uint64(f))
		pos := int64(stop.Line*t.Timing.CyclesPerLine + stop.Cycle)
		d := (estStop - pos) % int64(f)
		if d > int64(f)/2 {
			d -= int64(f)
		} else if d < -int64(f)/2 {
			d += int64(f)
		}
		if d > phaseSnap || d < -phaseSnap {
			phase, calibrated = int(d), false
		}
	}
	if !calibrated {
		t.Calibrated = false
		t.Phase = phase
	}

	capture := t.Captures
	frames := map[uint64]*Frame{}
	var order []uint64
	cache := map[uint16]int{}
	routineOf := func(pc uint16) int {
		if i, ok := cache[pc]; ok {
			return i
		}
		r, ok := src.RoutineAt(pc)
		if !ok {
			r = outsideRoutine(pc)
		}
		i := t.routineIndex(r)
		cache[pc] = i
		return i
	}
	for i, e := range entries {
		dur := lastLen
		if i+1 < len(entries) {
			dur = int(entries[i+1].Clock - e.Clock)
		}
		if dur <= 0 || dur > 4*t.Timing.CyclesPerLine {
			continue // a stall of the history, not code
		}
		ri := routineOf(e.PC)
		c := int64(e.Clock) - int64(phase)
		if c < 0 {
			continue
		}
		idx := uint64(c) / uint64(f)
		pos := int(uint64(c) % uint64(f))
		for dur > 0 {
			fr := frames[idx]
			if fr == nil {
				fr = &Frame{Capture: capture, Index: idx, Lines: make([][]Share, t.Timing.Lines)}
				frames[idx] = fr
				order = append(order, idx)
			}
			line := pos / t.Timing.CyclesPerLine
			take := min(dur, (line+1)*t.Timing.CyclesPerLine-pos)
			addShare(&fr.Lines[line], ri, take)
			fr.Covered += take
			dur -= take
			pos += take
			if pos >= f {
				pos -= f
				idx++
			}
		}
	}
	added := 0
	for _, idx := range order {
		fr := frames[idx]
		fr.Complete = fr.Covered >= f-4 && fr.Covered <= f+4
		for l := range fr.Lines {
			sort.SliceStable(fr.Lines[l], func(a, b int) bool { return fr.Lines[l][a].Cycles > fr.Lines[l][b].Cycles })
		}
		if len(t.Frames) >= MaxFrames {
			t.Frames = t.Frames[1:]
		}
		t.Frames = append(t.Frames, *fr)
		added++
	}
	t.Captures++
	return added, nil
}

func addShare(l *[]Share, routine, cycles int) {
	for i := range *l {
		if (*l)[i].Routine == routine {
			(*l)[i].Cycles += cycles
			return
		}
	}
	*l = append(*l, Share{routine, cycles})
}

// Merged is the frame number that selects the sum of the complete frames
// (or of all, when none is complete).
const Merged = -1

// lines returns, for a frame number or [Merged], the shares of every line.
func (t *Timeline) lines(frame int) ([][]Share, int) {
	if frame >= 0 && frame < len(t.Frames) {
		return t.Frames[frame].Lines, 1
	}
	use := t.completeFrames()
	if len(use) == 0 {
		for i := range t.Frames {
			use = append(use, i)
		}
	}
	out := make([][]Share, t.Timing.Lines)
	for _, fi := range use {
		for l, shares := range t.Frames[fi].Lines {
			for _, s := range shares {
				addShare(&out[l], s.Routine, s.Cycles)
			}
		}
	}
	for l := range out {
		sort.SliceStable(out[l], func(a, b int) bool { return out[l][a].Cycles > out[l][b].Cycles })
	}
	return out, len(use)
}

func (t *Timeline) completeFrames() []int {
	var use []int
	for i, f := range t.Frames {
		if f.Complete {
			use = append(use, i)
		}
	}
	return use
}

// Spans returns the runs of lines of one frame (or [Merged]) that a routine
// mostly occupies. A line belongs to the routine with the most cycles on it;
// lines nothing ran on (the history does not cover them) end a span.
func (t *Timeline) Spans(frame int) []Span {
	lines, _ := t.lines(frame)
	var out []Span
	for l, shares := range lines {
		if len(shares) == 0 {
			continue
		}
		r := shares[0].Routine
		if n := len(out); n > 0 && out[n-1].Routine == r && out[n-1].Last == l-1 {
			out[n-1].Last = l
			out[n-1].Cycles += shares[0].Cycles
			continue
		}
		out = append(out, Span{Routine: r, First: l, Last: l, Cycles: shares[0].Cycles})
	}
	return out
}

// LineShares returns the routines that ran on a raster line of a frame (or
// [Merged]), most cycles first, with the cycles averaged over the frames
// merged.
func (t *Timeline) LineShares(frame, line int) []Share {
	if line < 0 || line >= t.Timing.Lines {
		return nil
	}
	lines, n := t.lines(frame)
	if n <= 1 {
		return append([]Share(nil), lines[line]...)
	}
	out := append([]Share(nil), lines[line]...)
	for i := range out {
		out[i].Cycles = (out[i].Cycles + n/2) / n
	}
	return out
}

// RoutineStat is the time one routine takes per frame.
type RoutineStat struct {
	Routine
	Index  int
	Cycles float64 // per frame
	Lines  float64 // Cycles in raster lines
	Share  float64 // of the frame, 0 to 1
	// First and Last are the first and last raster line the routine ran on.
	First, Last int
}

// Stats returns the routines of a frame (or [Merged]) by cycles per frame,
// most first.
func (t *Timeline) Stats(frame int) []RoutineStat {
	lines, n := t.lines(frame)
	if n < 1 {
		n = 1
	}
	by := map[int]*RoutineStat{}
	for l, shares := range lines {
		for _, s := range shares {
			st := by[s.Routine]
			if st == nil {
				st = &RoutineStat{Routine: t.Routines[s.Routine], Index: s.Routine, First: l, Last: l}
				by[s.Routine] = st
			}
			st.Cycles += float64(s.Cycles) / float64(n)
			st.Last = l
		}
	}
	var out []RoutineStat
	f := float64(t.frameCycles())
	for _, st := range by {
		st.Lines = st.Cycles / float64(t.Timing.CyclesPerLine)
		st.Share = st.Cycles / f
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Cycles != out[j].Cycles {
			return out[i].Cycles > out[j].Cycles
		}
		return out[i].Index < out[j].Index
	})
	return out
}

// PlayerTime is the time the music player routines take per frame, in cycles
// and in raster lines; found is false when no routine is a player.
func (t *Timeline) PlayerTime(frame int) (cycles, lines float64, found bool) {
	for _, s := range t.Stats(frame) {
		if s.Player {
			cycles += s.Cycles
			found = true
		}
	}
	return cycles, cycles / float64(max(t.Timing.CyclesPerLine, 1)), found
}

// MapFiles returns the timeline with the files of the routines renamed: f
// gives the new name of a file and whether it changed. The timeline itself is
// not changed (it may be shared with other goroutines); t is returned when no
// file moves.
func (t *Timeline) MapFiles(f func(string) (string, bool)) *Timeline {
	if t == nil {
		return nil
	}
	var rs []Routine
	for i := range t.Routines {
		if n, ok := f(t.Routines[i].File); ok {
			if rs == nil {
				rs = append([]Routine(nil), t.Routines...)
			}
			rs[i].File = n
		}
	}
	if rs == nil {
		return t
	}
	c := *t
	c.Routines = rs
	return &c
}
