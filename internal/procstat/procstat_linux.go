package procstat

import (
	"syscall"
	"time"
)

func sample() (Stats, error) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return Stats{}, err
	}
	return Stats{
		CPU: time.Duration(ru.Utime.Nano() + ru.Stime.Nano()),
		// Linux reports ru_maxrss in kilobytes.
		PeakRSS: int64(ru.Maxrss) * 1024,
	}, nil
}
