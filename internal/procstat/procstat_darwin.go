package procstat

/*
#include <libproc.h>
#include <unistd.h>

// pz_peak_footprint returns the lifetime peak physical footprint in bytes,
// or 0 on error.
static unsigned long long pz_peak_footprint(void) {
	struct rusage_info_v4 ri;
	if (proc_pid_rusage(getpid(), RUSAGE_INFO_V4, (rusage_info_t *)&ri) != 0) {
		return 0;
	}
	return ri.ri_lifetime_max_phys_footprint;
}
*/
import "C"

import (
	"errors"
	"syscall"
	"time"
)

// sample uses the physical footprint, the number Activity Monitor shows.
// ru_maxrss on macOS also counts clean shared pages of system frameworks
// and reports about twice the real cost of a GUI process.
func sample() (Stats, error) {
	peak := C.pz_peak_footprint()
	if peak == 0 {
		return Stats{}, errors.New("procstat: proc_pid_rusage failed")
	}
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return Stats{}, err
	}
	return Stats{
		CPU:     time.Duration(ru.Utime.Nano() + ru.Stime.Nano()),
		PeakRSS: int64(peak),
	}, nil
}
