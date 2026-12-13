//go:build darwin && !ios && cgo

package appearance

/*
#cgo CFLAGS: -Werror -xobjective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation

#import <Foundation/Foundation.h>

static int pzDarkMode(void) {
	@autoreleasepool {
		NSString *s = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
		return (s != nil && [s caseInsensitiveCompare:@"Dark"] == NSOrderedSame) ? 1 : 0;
	}
}
*/
import "C"

// Dark reports whether the system look is dark (macOS: System Settings >
// Appearance). ok is false when it cannot be told.
func Dark() (dark, ok bool) { return C.pzDarkMode() != 0, true }
