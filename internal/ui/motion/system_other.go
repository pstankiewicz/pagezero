//go:build !windows && !linux && !(darwin && !ios && cgo)

package motion

// SystemReduced reports whether the system asks for less motion. Here it
// cannot be read without starting another program, so it reports no.
func SystemReduced() bool { return false }
