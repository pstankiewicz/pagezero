//go:build !cgo

package sid

// Version returns "" in a build without cgo: the emulation is not linked.
func Version() string { return "" }

// Available reports whether NewChip can make a real chip (false without
// cgo).
func Available() bool { return false }

// NewChip returns ErrNoChip in a build without cgo.
func NewChip(Model) (Chip, error) { return nil, ErrNoChip }
