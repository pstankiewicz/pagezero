//go:build pprof

package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/pprof"

	"pagezero/internal/ui"
)

// Profiling is only in builds with -tags pprof: linking runtime/pprof turns
// on the runtime's memory profiler, whose tables cost a release build RAM.

var cpuProfile = flag.String("cpuprofile", "", "write a CPU profile to this file (until the process exits)")

// startCPUProfile starts the CPU profile asked for with -cpuprofile.
func startCPUProfile() {
	if *cpuProfile == "" {
		return
	}
	f, err := os.Create(*cpuProfile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pagezero:", err)
		os.Exit(1)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		fmt.Fprintln(os.Stderr, "pagezero:", err)
		os.Exit(1)
	}
	ui.AtExit(func() { pprof.StopCPUProfile(); f.Close() })
}
