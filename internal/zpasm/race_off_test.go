//go:build !race

package zpasm

// speedFactor loosens the timing limits: the race detector makes code many
// times slower.
const speedFactor = 1
