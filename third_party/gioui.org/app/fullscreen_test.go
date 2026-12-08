// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"os"
	"strings"
	"testing"
)

// TestFullScreenTransitionsDoNotDraw guards the PageZero patch for the macOS
// full screen transitions (see PAGEZERO.md): windowWillEnterFullScreen: and
// windowWillExitFullScreen: must ask for a redraw, not draw a frame
// synchronously. A synchronous frame at the old size, followed by AppKit's
// resize in the same run loop turn, made the frame at the new size wait one
// second for a drawable with a limit of two drawables. The handlers need a
// real window and a Metal layer, so the check reads the source; it fails
// when a Gio upgrade brings back the synchronous draw.
func TestFullScreenTransitionsDoNotDraw(t *testing.T) {
	src, err := os.ReadFile("os_macos.m")
	if err != nil {
		t.Fatal(err)
	}
	for _, sel := range []string{"windowWillEnterFullScreen:", "windowWillExitFullScreen:"} {
		body, ok := methodBody(string(src), sel)
		if !ok {
			t.Errorf("%s: method not found in os_macos.m", sel)
			continue
		}
		if strings.Contains(body, "gio_onDraw(") {
			t.Errorf("%s draws synchronously (gio_onDraw); it must only mark the view for display", sel)
		}
		if !strings.Contains(body, "setNeedsDisplay:YES") {
			t.Errorf("%s does not mark the view for display", sel)
		}
	}
}

// methodBody returns the text between the braces of the Objective-C method
// whose declaration contains sel. It scans by hand and counts braces; the
// handlers it is used for contain no braces in strings or comments.
func methodBody(src, sel string) (string, bool) {
	i := strings.Index(src, "- (void)"+sel)
	if i < 0 {
		return "", false
	}
	open := strings.IndexByte(src[i:], '{')
	if open < 0 {
		return "", false
	}
	start := i + open + 1
	depth := 1
	for j := start; j < len(src); j++ {
		switch src[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start:j], true
			}
		}
	}
	return "", false
}
