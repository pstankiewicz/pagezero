//go:build !windows && !linux && !(darwin && !ios && cgo)

package appearance

// Dark cannot tell on this platform.
func Dark() (dark, ok bool) { return false, false }
