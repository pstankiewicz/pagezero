package vim

import (
	"math"
	"runtime"
	"strings"
	"testing"
	"time"
)

// timeKeys returns how long keys take on text of n copies of unit, the
// best of seven runs (a collection first, so garbage of an earlier run does
// not land in the timed one).
func timeKeys(t *testing.T, unit string, n int, keys string, check func(m *Machine)) time.Duration {
	t.Helper()
	best := time.Duration(1 << 62)
	for run := 0; run < 7; run++ {
		m, _ := newMachine(t, "|"+strings.Repeat(unit, n))
		ks := ParseKeys(keys, `\`)
		runtime.GC()
		start := time.Now()
		for _, k := range ks {
			m.Feed(k)
		}
		best = min(best, time.Since(start))
		if check != nil {
			check(m)
		}
	}
	return best
}

// TestScaling checks that commands repeated over every line cost time in
// proportion to the lines: twice the lines may take at most about twice
// the time (3x allows for noise; a copy of the whole text per change made
// it 4x).
func TestScaling(t *testing.T) {
	if testing.Short() || raceOn {
		t.Skip("timing")
	}
	const n = 5000
	for _, tc := range []struct {
		name, unit string
		keys       func(lines int) string
		want       func(m *Machine, lines int) bool
	}{
		{":g d", "line\nkeep\n", func(int) string { return ":g/line/d<CR>" },
			func(m *Machine, l int) bool { return m.buf.Lines() == l/2+1 }},
		{":g s", "line\nkeep\n", func(int) string { return ":g/line/s/i/I/<CR>" },
			func(m *Machine, l int) bool { return m.buf.ByteAt(1) == 'I' && m.buf.ByteAt(m.buf.Len()-9) == 'I' }},
		{":%s", strings.Repeat("line\nkeep\n", 20), func(int) string { return ":%s/i/I/g<CR>" }, nil},
		{":g normal", "line\nkeep\n", func(int) string { return ":g/line/norm Ax<CR>" },
			func(m *Machine, l int) bool { return m.buf.ByteAt(m.buf.Len()-7) == 'x' }},
		{":g m0", "line\nkeep\n", func(int) string { return ":g/^/m0<CR>" },
			func(m *Machine, l int) bool { return m.buf.ByteAt(1) == 'k' }},
		{":g join", "line\nkeep\n", func(int) string { return ":g/line/j<CR>" },
			func(m *Machine, l int) bool { return m.buf.Lines() == l/2+1 }},
		{"dot in a macro", "ab\n", func(l int) string { return "A!<Esc>jqw.jq" + itoa(l-2) + "@w" },
			func(m *Machine, l int) bool { return m.buf.ByteAt(m.buf.Len()-2) == '!' }},
		{"macro", "ab\n", func(l int) string { return "qqA!<Esc>jq" + itoa(l-1) + "@q" },
			func(m *Machine, l int) bool { return m.buf.ByteAt(m.buf.Len()-2) == '!' }},
		{"dd count", "ab\n", func(l int) string { return itoa(l-1) + "dd" }, nil},
		{":%norm", "ab\n", func(l int) string { return ":%norm x<CR>" },
			func(m *Machine, l int) bool { return m.buf.Len() == 2*l }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := strings.Count(tc.unit, "\n")
			check := func(l int) func(*Machine) {
				if tc.want == nil {
					return nil
				}
				return func(m *Machine) {
					if !tc.want(m, l) {
						t.Fatalf("wrong result for %d lines", l)
					}
				}
			}
			// Load can inflate one side of the ratio. A quadratic cost gives
			// about 4x every time, so the best of a few attempts still
			// tells linear from quadratic.
			ratio := math.MaxFloat64
			for attempt := 0; attempt < 4 && ratio > 3; attempt++ {
				t1 := timeKeys(t, tc.unit, n, tc.keys(n*lines), check(n*lines))
				t2 := timeKeys(t, tc.unit, 2*n, tc.keys(2*n*lines), check(2*n*lines))
				r := float64(t2) / float64(max(t1, time.Millisecond))
				t.Logf("%v for %d lines, %v for %d (x%.2f)", t1, n*lines, t2, 2*n*lines, r)
				ratio = min(ratio, r)
			}
			if ratio > 3 {
				t.Errorf("twice as many lines took x%.2f the time at best", ratio)
			}
		})
	}
}
