//go:build !windows

package procjob

// Assign does nothing outside Windows (see the package comment).
func Assign(int) error { return nil }
