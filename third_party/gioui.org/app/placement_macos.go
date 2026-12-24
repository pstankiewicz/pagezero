// SPDX-License-Identifier: Unlicense OR MIT

//go:build darwin && !ios

package app

/*
#include <AppKit/AppKit.h>

// Cocoa's global coordinates have y going up from the bottom of the first
// screen (the one with the menu bar); Placement has y going down from its top.
static CGFloat pz_primaryScreenTop(void) {
	@autoreleasepool {
		NSArray<NSScreen *> *screens = [NSScreen screens];
		if ([screens count] == 0) {
			return 0;
		}
		return NSMaxY([[screens objectAtIndex:0] frame]);
	}
}

static int pz_screenCount(void) {
	@autoreleasepool {
		return (int)[[NSScreen screens] count];
	}
}

static NSRect pz_screenVisibleFrame(int i) {
	@autoreleasepool {
		NSArray<NSScreen *> *screens = [NSScreen screens];
		if (i < 0 || i >= (int)[screens count]) {
			return NSZeroRect;
		}
		return [[screens objectAtIndex:i] visibleFrame];
	}
}

static NSRect pz_viewWindowFrame(CFTypeRef viewRef) {
	@autoreleasepool {
		NSWindow *window = [(__bridge NSView *)viewRef window];
		if (window == nil) {
			return NSZeroRect;
		}
		return [window frame];
	}
}

static NSRect pz_viewScreenVisibleFrame(CFTypeRef viewRef) {
	@autoreleasepool {
		NSScreen *screen = [[(__bridge NSView *)viewRef window] screen];
		if (screen == nil) {
			return NSZeroRect;
		}
		return [screen visibleFrame];
	}
}

static void pz_setFrameTopLeft(CFTypeRef windowRef, CGFloat x, CGFloat y) {
	@autoreleasepool {
		NSWindow *window = (__bridge NSWindow *)windowRef;
		[window setFrameTopLeftPoint:NSMakePoint(x, y)];
	}
}
*/
import "C"

import (
	"image"
	"math"
)

func init() {
	workAreasFn = macosWorkAreas
}

// flipRect converts a Cocoa rectangle to the y-down coordinates of Placement;
// top is the top edge of the first screen in Cocoa's coordinates.
func flipRect(r C.NSRect, top float64) image.Rectangle {
	w, h := float64(r.size.width), float64(r.size.height)
	if w <= 0 || h <= 0 {
		return image.Rectangle{}
	}
	x0 := int(math.Round(float64(r.origin.x)))
	y0 := int(math.Round(top - float64(r.origin.y) - h))
	return image.Rect(x0, y0, x0+int(math.Round(w)), y0+int(math.Round(h)))
}

// macosWorkAreas lists the visible frames of the screens.
func macosWorkAreas() []image.Rectangle {
	<-launched
	var areas []image.Rectangle
	done := make(chan struct{})
	runOnMain(func() {
		defer close(done)
		top := float64(C.pz_primaryScreenTop())
		n := min(int(C.pz_screenCount()), 64)
		for i := range n {
			if r := flipRect(C.pz_screenVisibleFrame(C.int(i)), top); !r.Empty() {
				areas = append(areas, r)
			}
		}
	})
	<-done
	return areas
}

func (w *window) placement() (Placement, bool) {
	if w.view == 0 {
		return Placement{}, false
	}
	top := float64(C.pz_primaryScreenTop())
	f := flipRect(C.pz_viewWindowFrame(w.view), top)
	if f.Empty() {
		return Placement{}, false
	}
	return Placement{Frame: f, WorkArea: flipRect(C.pz_viewScreenVisibleFrame(w.view), top)}, true
}

// setTopLeft moves the window's outer top-left corner to p, in the
// coordinates of Placement.
func setTopLeft(window C.CFTypeRef, p image.Point) {
	top := float64(C.pz_primaryScreenTop())
	C.pz_setFrameTopLeft(window, C.CGFloat(p.X), C.CGFloat(top-float64(p.Y)))
}
