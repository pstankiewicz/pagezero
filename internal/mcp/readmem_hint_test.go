package mcp

import "testing"

// R77-P5: read_memory writes a file with path, so it is not a read only tool
// (as screen with png), and its hints say so.
func TestReadMemoryIsNotReadOnly(t *testing.T) {
	for _, tl := range []*tool{toolReadMemory, toolScreen} {
		if tl.readOnly {
			t.Errorf("%s is marked read only but writes files", tl.name)
		}
	}
}
