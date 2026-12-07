//go:build darwin && !ios

package ui

/*
#cgo CFLAGS: -Werror -xobjective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#import <AppKit/AppKit.h>
#import <objc/runtime.h>

// pzNativeDrop is the Go function below: the dropped paths, one per line.
extern void pzNativeDrop(char *paths);

// The drop target is Gio's own NSView. Its class does not implement the
// NSDraggingDestination methods, so they are added to the class at run time
// and the view registers for file URLs. All of it runs on the main thread.

#define PZ_MAX_FILES 64
#define PZ_MAX_PATH 4096

static NSArray *pz_drag_urls(id<NSDraggingInfo> info) {
	NSDictionary *opts = @{NSPasteboardURLReadingFileURLsOnlyKey: @YES};
	return [[info draggingPasteboard] readObjectsForClasses:@[[NSURL class]] options:opts];
}

static NSDragOperation pz_dragging(id self, SEL _cmd, id<NSDraggingInfo> info) {
	return [pz_drag_urls(info) count] > 0 ? NSDragOperationCopy : NSDragOperationNone;
}

static BOOL pz_prepare_drag(id self, SEL _cmd, id<NSDraggingInfo> info) {
	return [pz_drag_urls(info) count] > 0;
}

static BOOL pz_perform_drag(id self, SEL _cmd, id<NSDraggingInfo> info) {
	@autoreleasepool {
		NSMutableString *all = [NSMutableString string];
		int n = 0;
		for (NSURL *u in pz_drag_urls(info)) {
			NSString *p = [u path];
			if (p == nil || [p length] == 0 || [p length] > PZ_MAX_PATH || [p containsString:@"\n"]) {
				continue;
			}
			[all appendString:p];
			[all appendString:@"\n"];
			if (++n == PZ_MAX_FILES) {
				break;
			}
		}
		if (n == 0) {
			return NO;
		}
		pzNativeDrop((char *)[all UTF8String]);
		return YES;
	}
}

static void pz_add_method(Class c, SEL sel, IMP imp, const char *ret) {
	char types[32];
	snprintf(types, sizeof types, "%s@:@", ret);
	class_addMethod(c, sel, imp, types); // NO when the class has it already
}

// pz_register_drop makes the view of a Gio window accept dropped files.
static void pz_register_drop(uintptr_t viewRef) {
	NSView *view = (__bridge NSView *)(void *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		Class c = object_getClass(view);
		pz_add_method(c, @selector(draggingEntered:), (IMP)pz_dragging, @encode(NSDragOperation));
		pz_add_method(c, @selector(draggingUpdated:), (IMP)pz_dragging, @encode(NSDragOperation));
		pz_add_method(c, @selector(prepareForDragOperation:), (IMP)pz_prepare_drag, @encode(BOOL));
		pz_add_method(c, @selector(performDragOperation:), (IMP)pz_perform_drag, @encode(BOOL));
		[view registerForDraggedTypes:@[NSPasteboardTypeFileURL]];
	});
}
*/
import "C"

import (
	"strings"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/io/event"
)

// dropSink receives the paths of a drop; there is one window.
var dropSink atomic.Pointer[func([]string)]

// registeredView is the NSView that already accepts drops.
var registeredView uintptr

// nativeDropListen registers the window's view for dropped files when its
// native view event arrives.
func nativeDropListen(ev event.Event, deliver func([]string)) {
	v, ok := ev.(app.AppKitViewEvent)
	if !ok || v.View == 0 {
		return
	}
	dropSink.Store(&deliver)
	if v.View == registeredView {
		return
	}
	registeredView = v.View
	C.pz_register_drop(C.uintptr_t(v.View))
}

//export pzNativeDrop
func pzNativeDrop(paths *C.char) {
	f := dropSink.Load()
	if f == nil {
		return
	}
	(*f)(splitDropLines(C.GoString(paths)))
}

// splitDropLines cuts the newline-separated list the Objective-C side makes.
func splitDropLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}
