//go:build darwin && !ios

package ui

/*
#cgo CFLAGS: -Werror -xobjective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework QuartzCore

#import <AppKit/AppKit.h>
#import <QuartzCore/CAMetalLayer.h>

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
*/
import "C"

import (
	"gioui.org/app"
	"gioui.org/io/event"
)

// limitDrawables is called for every window event. On the native view event
// it caps the number of drawables of the Metal layer.
func limitDrawables(ev event.Event) {
	if v, ok := ev.(app.AppKitViewEvent); ok && v.View != 0 {
		C.pz_limit_drawables(C.uintptr_t(v.View))
	}
}
