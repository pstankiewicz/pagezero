//go:build !race

package vim

// raceOn skips the timing tests: the race detector distorts the times.
const raceOn = false
