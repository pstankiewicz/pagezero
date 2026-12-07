//go:build darwin && !ios

package ui

/*
#cgo CFLAGS: -Werror -xobjective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework QuartzCore -framework CoreVideo

#import <AppKit/AppKit.h>
#import <QuartzCore/CAMetalLayer.h>
#import <CoreVideo/CoreVideo.h>

// pz_limit_drawables caps the CAMetalLayer of a Gio view at two drawables.
// Gio leaves the default of three. Every drawable of a 2048x1440 px window
// is an 11.8 MB IOSurface that counts in the process footprint.
static void pz_limit_drawables(uintptr_t viewRef) {
	@autoreleasepool {
		NSView *view = (__bridge NSView *)(void *)viewRef;
		CALayer *layer = view.layer;
		if ([layer isKindOfClass:[CAMetalLayer class]]) {
			((CAMetalLayer *)layer).maximumDrawableCount = 2;
		}
	}
}

// pz_display_link_ok reports whether a display link can be created. It is the
// call Gio makes first when it opens a window, and it fails when there is no
// active display (all displays asleep, lid closed, screen not available).
static int pz_display_link_ok(void) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
	CVDisplayLinkRef dl = NULL;
	CVReturn r = CVDisplayLinkCreateWithActiveCGDisplays(&dl);
	if (r != kCVReturnSuccess || dl == NULL) {
		return 0;
	}
	CVDisplayLinkRelease(dl);
	return 1;
#pragma clang diagnostic pop
}
*/
import "C"

import (
	"gioui.org/app"
	"gioui.org/io/event"
)

// nativeDisplayLinkOK reports whether Gio will be able to create its display
// link, see CheckDisplay.
func nativeDisplayLinkOK() bool { return C.pz_display_link_ok() != 0 }

// limitDrawables is called for every window event. On the native view event
// it caps the number of drawables of the Metal layer.
func limitDrawables(ev event.Event) {
	if v, ok := ev.(app.AppKitViewEvent); ok && v.View != 0 {
		C.pz_limit_drawables(C.uintptr_t(v.View))
	}
}
