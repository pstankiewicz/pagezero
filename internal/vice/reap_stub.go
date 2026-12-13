//go:build linux || windows

package vice

// The system ends VICE with the IDE here (proc_linux.go, proc_windows.go).
func listProcesses() []reapProc { return nil }

func killProcess(int, bool) {}
