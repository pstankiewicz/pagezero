//go:build race

package search

// speedFactor loosens the timing limits: the race detector makes code many
// times slower.
const speedFactor = 25
