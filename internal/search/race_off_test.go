//go:build !race

package search

// speedFactor loosens the timing limits under the race detector.
const speedFactor = 1
