//go:build !pprof

package ui

import "errors"

// writeHeapFile cannot write a heap profile without runtime/pprof, which
// only builds with -tags pprof link (see bench_pprof.go).
func writeHeapFile(string) error {
	return errors.New("this build has no profiler; build with -tags pprof")
}
