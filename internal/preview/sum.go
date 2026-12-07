package preview

import (
	"strconv"
	"strings"

	"pagezero/internal/m6502"
)

// Sum is the total of a selection of rows.
type Sum struct {
	// MinCycles counts every instruction at its base cycle count, MaxCycles
	// with every page crossing and every branch taken to another page.
	MinCycles, MaxCycles int
	Bytes                int
	Instrs               int // instructions in the selection; 0: no cycles to show
	Rows                 int
}

// SumRows adds up the rows of a listing selected by index. An index out of
// range is ignored; an index equal to the one before it counts once.
func SumRows(l *Listing, rows []int) Sum {
	var s Sum
	last := -1
	for _, i := range rows {
		if i < 0 || i >= len(l.Rows) || i == last {
			continue
		}
		last = i
		s.add(&l.Rows[i])
	}
	return s
}

// SumSpan adds up the rows [from, to] (inclusive, either order).
func SumSpan(l *Listing, from, to int) Sum {
	if from > to {
		from, to = to, from
	}
	from, to = max(from, 0), min(to, len(l.Rows)-1)
	var s Sum
	for i := from; i <= to; i++ {
		s.add(&l.Rows[i])
	}
	return s
}

// SumLines adds up the rows of the source lines from..to of a file
// (1-based, inclusive): a selection in the high-level source.
func SumLines(l *Listing, file string, from, to int) Sum {
	return SumRows(l, l.RowsOfLines(file, from, to))
}

func (s *Sum) add(r *Row) {
	s.Rows++
	s.Bytes += r.Size
	if r.Kind != KindInstr {
		return
	}
	s.Instrs++
	s.MinCycles += r.Cycles
	s.MaxCycles += r.Cycles
	switch r.Extra {
	case m6502.ExtraPage:
		s.MaxCycles++
	case m6502.ExtraBranch:
		s.MaxCycles += 2
	}
}

// CyclesText is the cycles as "13–16", or "13" when they are fixed.
func (s Sum) CyclesText() string {
	if s.MinCycles == s.MaxCycles {
		return strconv.Itoa(s.MinCycles)
	}
	return strconv.Itoa(s.MinCycles) + "–" + strconv.Itoa(s.MaxCycles)
}

// String is the panel's line, "Σ 13–16 cycles · 9 B". Without instructions
// (BASIC, data) the cycles are left out. The panel translates the words
// itself; this is the canonical form for logs and tests.
func (s Sum) String() string {
	var b strings.Builder
	b.WriteString("Σ ")
	if s.Instrs > 0 {
		b.WriteString(s.CyclesText())
		b.WriteString(" cycles · ")
	}
	b.WriteString(strconv.Itoa(s.Bytes))
	b.WriteString(" B")
	return b.String()
}
