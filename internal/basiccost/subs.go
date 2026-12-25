package basiccost

import (
	"sort"
	"strconv"
	"strings"
)

// SubStat is the measured time of a SUB, PROC or FUNCTION: the sum over the
// BASIC lines whose first source line lies in its block. It is the time of
// its own lines only: a call it makes to another SUB is that SUB's time, not
// its caller's (the interpreter keeps no call stack PageZero could follow).
type SubStat struct {
	Sub
	Cycles  uint64  `json:"cycles,omitempty"`
	Samples uint64  `json:"samples,omitempty"`
	Percent float64 `json:"percent"`
	// Entries are the starts of its first BASIC line: the calls, plus the
	// turns of a loop that begins on that line.
	Entries uint64 `json:"entries,omitempty"`
	Lines   int    `json:"basic_lines"` // BASIC lines that ran
}

// SubOf is the index in Subs of the block a source line (1-based) lies in,
// the innermost when blocks nest; -1 for none.
func (st *Static) SubOf(file string, line int) int {
	if st == nil || len(st.Subs) == 0 {
		return -1
	}
	k := fileKey(file)
	// Subs is sorted by file, then line: the last block of the file that
	// starts at or before the line and ends at or after it.
	i := sort.Search(len(st.Subs), func(i int) bool {
		s := st.Subs[i]
		if fk := fileKey(s.File); fk != k {
			return fk > k
		}
		return s.Line > line
	})
	for j := i - 1; j >= 0 && j >= i-8; j-- { // nested blocks are few
		s := st.Subs[j]
		if fileKey(s.File) != k {
			break
		}
		if s.Line <= line && line <= s.End {
			return j
		}
	}
	return -1
}

// SubStats sums a profile by SUB, PROC and FUNCTION, hottest first. Lines
// outside every block are left out (their time is in the line list).
func (st *Static) SubStats(p *Profile) []SubStat {
	if st == nil || p == nil || len(st.Subs) == 0 {
		return nil
	}
	out := make([]SubStat, len(st.Subs))
	for i, s := range st.Subs {
		out[i].Sub = s
	}
	seen := make([]bool, len(out))
	for _, l := range st.Lines {
		if len(l.Parts) == 0 {
			continue
		}
		pt := l.Parts[0]
		i := st.SubOf(pt.File, pt.Line)
		if i < 0 {
			continue
		}
		ls, ok := p.Stat(l.Number)
		o := &out[i]
		if !seen[i] {
			seen[i] = true
			o.Entries = ls.Count // the block's first BASIC line
		}
		if !ok {
			continue
		}
		o.Cycles += ls.Cycles
		o.Samples += ls.Samples
		o.Percent += ls.Percent
		o.Lines++
	}
	kept := out[:0]
	for _, o := range out {
		if o.Lines > 0 {
			o.Percent = float64(int64(o.Percent*100+0.5)) / 100
			kept = append(kept, o)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		wi, wj := kept[i].Cycles+kept[i].Samples, kept[j].Cycles+kept[j].Samples
		if wi != wj {
			return wi > wj
		}
		return kept[i].Name < kept[j].Name
	})
	return kept
}

// Span is the time between passing two BASIC lines: from each start of
// From to the next start of To (From == To: from one start to the next).
// Cycles are CPU cycles, interrupts included; jiffies are the change of the
// TI clock ($A0-$A2) the program itself would read.
type Span struct {
	From int `json:"from_basic_line"`
	To   int `json:"to_basic_line"`
	// Count is how often the span closed; Open says From was passed last
	// without reaching To.
	Count      uint64  `json:"count"`
	MinCycles  uint64  `json:"min_cycles"`
	AvgCycles  uint64  `json:"avg_cycles"`
	MaxCycles  uint64  `json:"max_cycles"`
	MinJiffies uint64  `json:"min_jiffies"`
	AvgJiffies float64 `json:"avg_jiffies"`
	MaxJiffies uint64  `json:"max_jiffies"`
	Open       bool    `json:"open,omitempty"`
}

// SpanFromCounts makes a Span from the sums of a run.
func SpanFromCounts(from, to int, count, minC, maxC, sumC, minJ, maxJ, sumJ uint64, open bool) *Span {
	s := &Span{From: from, To: to, Count: count, Open: open}
	if count > 0 {
		s.MinCycles, s.MaxCycles, s.AvgCycles = minC, maxC, sumC/count
		s.MinJiffies, s.MaxJiffies = minJ, maxJ
		s.AvgJiffies = float64(int64(float64(sumJ)/float64(count)*100+0.5)) / 100
	}
	return s
}

// ResolveLine reads the end of a span: a BASIC line number ("120") or a
// source line ("main.sbas:12", 1-based; a structured BASIC line with no
// code moves to the next one that has some). It returns the BASIC line,
// and for a source line inside a packed BASIC line, shared true: the span
// then starts or ends at the start of that BASIC line.
func (st *Static) ResolveLine(spec string) (number int, shared bool, ok bool) {
	spec = strings.TrimSpace(spec)
	if st == nil || spec == "" || len(spec) > 400 {
		return 0, false, false
	}
	if n, err := strconv.Atoi(spec); err == nil {
		_, ok := st.LineIndex(n)
		return n, false, ok
	}
	i := strings.LastIndexByte(spec, ':')
	if i <= 0 {
		return 0, false, false
	}
	line, err := strconv.Atoi(spec[i+1:])
	if err != nil || line < 1 {
		return 0, false, false
	}
	file := spec[:i]
	cs := st.cells[fileKey(file)]
	for l := line - 1; l < len(cs) && l < line-1+1000; l++ {
		if c := cs[l]; c.OK {
			return c.Basic, !c.First, true
		}
	}
	return 0, false, false
}
