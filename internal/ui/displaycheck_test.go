package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestWaitForDisplay(t *testing.T) {
	oldOK, oldSleep := displayLinkOK, displaySleep
	t.Cleanup(func() { displayLinkOK, displaySleep = oldOK, oldSleep })

	probes := 0
	displayLinkOK = func() bool { probes++; return probes > 2 } // fails twice
	var slept []time.Duration
	displaySleep = func(d time.Duration) { slept = append(slept, d) }

	var out bytes.Buffer
	WaitForDisplay(&out)

	if probes != 3 {
		t.Errorf("probes = %d, want 3", probes)
	}
	if len(slept) != 2 || slept[0] != time.Second || slept[1] != time.Second {
		t.Errorf("sleeps = %v, want two of 1s", slept)
	}
	if n := strings.Count(out.String(), "no active display"); n != 1 {
		t.Errorf("message printed %d times, want once: %q", n, out.String())
	}
}

func TestWaitForDisplayImmediate(t *testing.T) {
	oldOK, oldSleep := displayLinkOK, displaySleep
	t.Cleanup(func() { displayLinkOK, displaySleep = oldOK, oldSleep })
	displayLinkOK = func() bool { return true }
	displaySleep = func(time.Duration) { t.Error("slept although a display is active") }

	var out bytes.Buffer
	WaitForDisplay(&out)
	if out.Len() != 0 {
		t.Errorf("unexpected output %q", out.String())
	}
}

// TestNativeDisplayLinkOK only makes sure the native probe runs and returns
// without crashing; its result depends on the machine (a headless runner has
// no display).
func TestNativeDisplayLinkOK(t *testing.T) {
	t.Logf("native display link available: %v", nativeDisplayLinkOK())
}
