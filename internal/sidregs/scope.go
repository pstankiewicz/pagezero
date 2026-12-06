package sidregs

import "sort"

// ScopeSpan chooses the part of a voice's recent samples that an oscilloscope
// draws, so that a held note looks the same in every frame: it starts at a
// rising crossing of the middle level (the trigger) and covers a whole number
// of periods of the wave.
//
// The period is the median distance between the rising crossings found in the
// samples (a crossing needs the wave to fall below the middle by an eighth of
// its height first, so noise on a flat part does not trigger). The span is as
// many periods as fit with one period to spare, at most maxPeriods, and at
// least one. The last crossing that leaves room for the span is the start, so
// the newest data is shown.
//
// When there is nothing to trigger on (silence, noise with a crossing every few
// samples, fewer than two crossings, a period longer than half the samples),
// the whole of the samples is returned (start 0, end len(samples)).
func ScopeSpan(samples []int16, maxPeriods int) (start, end int) {
	n := len(samples)
	whole := func() (int, int) { return 0, n }
	if n < 64 || maxPeriods < 1 {
		return whole()
	}
	lo, hi := samples[0], samples[0]
	for _, s := range samples {
		lo, hi = min(lo, s), max(hi, s)
	}
	height := int(hi) - int(lo)
	if height < 64 {
		return whole() // silence
	}
	mid := (int(hi) + int(lo)) / 2
	low := mid - height/8
	var cross []int
	armed := false
	for i, s := range samples {
		v := int(s)
		switch {
		case v < low:
			armed = true
		case armed && v >= mid:
			cross = append(cross, i)
			armed = false
		}
	}
	if len(cross) < 2 {
		return whole()
	}
	gaps := make([]int, len(cross)-1)
	for i := range gaps {
		gaps[i] = cross[i+1] - cross[i]
	}
	sort.Ints(gaps)
	period := gaps[len(gaps)/2]
	if period < 8 || 2*period > n {
		return whole()
	}
	periods := min(max(n/period-1, 1), maxPeriods)
	span := periods * period
	// The last crossing with room for the span.
	k := -1
	for i, c := range cross {
		if c+span <= n {
			k = i
		}
	}
	if k < 0 {
		return whole()
	}
	start = cross[k]
	end = start + span
	// Use the crossing that ends the span when there is one: it is exact for a
	// wave whose period is not a whole number of samples.
	for _, c := range cross[k+1:] {
		if abs(c-end) <= period/8+1 {
			end = c
			break
		}
	}
	return start, min(end, n)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
