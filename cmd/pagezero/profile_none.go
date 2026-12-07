//go:build !pprof

package main

// startCPUProfile does nothing: -cpuprofile needs a build with -tags pprof
// (see profile_pprof.go).
func startCPUProfile() {}
