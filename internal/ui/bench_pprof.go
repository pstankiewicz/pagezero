//go:build pprof

package ui

import (
	"os"
	"runtime/pprof"
)

// writeHeapFile writes the heap profile. Only builds with -tags pprof link
// runtime/pprof: linking it turns on the runtime's memory profiler, whose
// tables cost a release build RAM.
func writeHeapFile(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := pprof.Lookup("heap").WriteTo(f, 0); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
