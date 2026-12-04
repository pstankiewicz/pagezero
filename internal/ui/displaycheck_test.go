package ui

import (
	"errors"
	"testing"
)

func TestCheckDisplay(t *testing.T) {
	old := displayLinkOK
	t.Cleanup(func() { displayLinkOK = old })

	displayLinkOK = func() bool { return false }
	if err := CheckDisplay(); !errors.Is(err, ErrNoDisplay) {
		t.Fatalf("CheckDisplay without display = %v, want ErrNoDisplay", err)
	}
	displayLinkOK = func() bool { return true }
	if err := CheckDisplay(); err != nil {
		t.Fatalf("CheckDisplay with display = %v, want nil", err)
	}
}

// TestNativeDisplayLinkOK only makes sure the native probe runs and returns
// without crashing; its result depends on the machine (a headless runner has
// no display).
func TestNativeDisplayLinkOK(t *testing.T) {
	t.Logf("native display link available: %v", nativeDisplayLinkOK())
}
