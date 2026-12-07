package templates

import (
	"testing"

	"pagezero/internal/testenv"
)

// The tests run with the user folders (settings, session, Vim configuration,
// caches) in a temporary folder, never the real ones.
func TestUserFoldersAreIsolated(t *testing.T) { testenv.RequireIsolated(t) }
