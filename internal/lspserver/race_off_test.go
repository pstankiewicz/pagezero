//go:build !race

package lspserver

// speedFactor loosens the timing limits under the race detector.
const speedFactor = 1
