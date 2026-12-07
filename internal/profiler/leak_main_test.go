package profiler

import (
	"testing"

	"pagezero/internal/leakcheck"
)

// TestMain fails the package when its tests leave goroutines running.
func TestMain(m *testing.M) { leakcheck.VerifyTestMain(m) }
