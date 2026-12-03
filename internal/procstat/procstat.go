// Package procstat reads resource usage of the current process.
//
// It exists for the light-weight budgets: peak memory and CPU time are
// measured the same way on Windows, Linux and macOS.
package procstat

import "time"

// Stats is a snapshot of the current process.
type Stats struct {
	CPU     time.Duration // user + system CPU time since process start
	PeakRSS int64         // peak memory in bytes: see below

	// PeakRSS is the peak resident set on Linux (ru_maxrss), the peak
	// working set on Windows and the peak physical footprint on macOS.
}

// Sample returns the current Stats.
func Sample() (Stats, error) { return sample() }
