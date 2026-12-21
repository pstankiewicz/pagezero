//go:build race

package lspserver

// speedFactor loosens the timing limits: the race detector makes code many
// times slower.
const speedFactor = 20
