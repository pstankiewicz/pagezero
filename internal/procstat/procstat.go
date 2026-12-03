// Package procstat reads resource usage of the current process.
//
// It exists for the light-weight budgets. Memory is the number a user sees
// in the system's task manager, not the raw resident set: on Linux and
// macOS the resident set also counts shared library pages (the GPU driver
// alone can add 60+ MB), which says nothing about the cost of PageZero.
package procstat

import "time"

// Stats is a snapshot of the current process.
type Stats struct {
	CPU time.Duration // user + system CPU time since process start

	// Memory in bytes:
	//   - Linux: private memory now (Private_Clean + Private_Dirty from
	//     /proc/self/smaps_rollup, the unique set size);
	//   - macOS: lifetime peak physical footprint (Activity Monitor);
	//   - Windows: peak working set.
	Memory int64
}

// Sample returns the current Stats.
func Sample() (Stats, error) { return sample() }
