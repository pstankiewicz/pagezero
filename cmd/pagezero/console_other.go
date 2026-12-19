//go:build !windows

package main

// attachConsole does nothing: only a Windows build, which has no console of
// its own, needs it.
func attachConsole() {}
