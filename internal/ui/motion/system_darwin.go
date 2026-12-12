//go:build darwin && !ios && cgo

package motion

/*
#cgo CFLAGS: -Werror -xobjective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#import <AppKit/AppKit.h>

static int pzReduceMotion(void) {
	@autoreleasepool {
		return [[NSWorkspace sharedWorkspace] accessibilityDisplayShouldReduceMotion] ? 1 : 0;
	}
}
*/
import "C"

// SystemReduced reports whether the system asks for less motion (macOS:
// Accessibility > Display > Reduce motion).
func SystemReduced() bool { return C.pzReduceMotion() != 0 }
