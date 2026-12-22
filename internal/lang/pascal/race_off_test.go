//go:build !race

package pascal

// speedFactor loosens the timing limits under the race detector.
const speedFactor = 1
