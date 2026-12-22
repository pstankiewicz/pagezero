//go:build !race

package langedit

// speedFactor loosens the timing limits under the race detector.
const speedFactor = 1
