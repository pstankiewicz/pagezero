//go:build race

package debuginfo

// raceEnabled is true under the race detector, which slows code 5 to 20
// times and unevenly; the timing tests allow for it.
const raceEnabled = true
