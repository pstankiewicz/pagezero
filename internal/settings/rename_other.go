//go:build !windows

package settings

// renameBusy is false off Windows: a rename over an open file just works.
func renameBusy(error) bool { return false }
