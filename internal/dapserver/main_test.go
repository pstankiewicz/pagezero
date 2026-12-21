package dapserver

import (
	"testing"

	"pagezero/internal/testenv"
)

// TestMain removes the isolated home folder of the test binary on exit.
func TestMain(m *testing.M) { testenv.Main(m) }
