//go:build darwin && !ios

// The native menu bar of macOS: see nativemenu.go and nativemenu_darwin.go.
// The classes are here and not in the cgo preamble, which cgo compiles twice.

#include "nativemenu_darwin.h"
#include "_cgo_export.h"
#import <objc/runtime.h>

// PZMenu is a menu of the bar. The bar itself (pzBar) passes a key on only
// to the menus whose items act on their keys (pzPerforms: the application,
// Services and Window menus). The IDE's menus only show their keys; the key
// goes on to the window, where the keymap handles it.
@interface PZMenu : NSMenu
@property BOOL pzBar;
@property BOOL pzPerforms;
@end

@implementation PZMenu
- (BOOL)performKeyEquivalent:(NSEvent *)event {
	if (self.pzBar) {
		for (NSMenuItem *it in self.itemArray) {
			NSMenu *m = it.submenu;
			if ([m isKindOfClass:[PZMenu class]] && ((PZMenu *)m).pzPerforms && [m performKeyEquivalent:event]) {
				return YES;
			}
		}
		return NO;
	}
	return self.pzPerforms ? [super performKeyEquivalent:event] : NO;
}
@end

// All of these live on the main thread.
static NSArray *pzItems; // the NSMenuItem of each row, NSNull for separators and ends
static NSData *pzState;  // the state byte of each row
static uint32_t pzGen;

// pz_nm_state_of returns the state of the row of an item's tag, 0 when the
// tag is of other rows.
static unsigned char pz_nm_state_of(NSInteger tag) {
	uint64_t t = (uint64_t)tag;
	NSUInteger i = (NSUInteger)(uint32_t)t;
	if ((uint32_t)(t >> 32) != pzGen || i >= pzState.length) {
		return 0;
	}
	return ((const unsigned char *)pzState.bytes)[i];
}

// PZMenuTarget runs the IDE's items and is the delegate of the IDE's menus.
@interface PZMenuTarget : NSObject <NSMenuDelegate>
@end

@implementation PZMenuTarget
- (void)pzAction:(NSMenuItem *)item {
	// A command needs the window: a minimized one draws no frames.
	for (NSWindow *w in NSApp.windows) {
		if (w.isMiniaturized) {
			[w deminiaturize:nil];
		}
	}
	pzNativeMenuAction((uint64_t)item.tag);
}
// The menus that AppKit enables (the application menu: About, Settings,
// Quit) ask here; the IDE's menus are enabled by their state directly.
- (BOOL)validateMenuItem:(NSMenuItem *)item {
	return (pz_nm_state_of(item.tag) & 1) != 0;
}
- (void)menuWillOpen:(NSMenu *)menu {
	pzNativeMenuOpened();
}
// The IDE's menus never claim a key: the window handles it.
- (BOOL)menuHasKeyEquivalent:(NSMenu *)menu forEvent:(NSEvent *)event target:(id *)target action:(SEL *)action {
	return NO;
}
@end

static PZMenuTarget *pzTarget;

static SEL pz_role_action(int role) {
	switch (role) {
	case PZ_HIDE: return @selector(hide:);
	case PZ_HIDE_OTHERS: return @selector(hideOtherApplications:);
	case PZ_SHOW_ALL: return @selector(unhideAllApplications:);
	case PZ_MINIMIZE: return @selector(performMiniaturize:);
	case PZ_ZOOM: return @selector(performZoom:);
	case PZ_FULLSCREEN: return @selector(toggleFullScreen:);
	case PZ_BRING_ALL: return @selector(arrangeInFront:);
	}
	return @selector(pzAction:);
}

static void pz_nm_set_state(NSMenuItem *it, unsigned char st) {
	BOOL en = (st & 1) != 0;
	if (it.enabled != en) {
		it.enabled = en;
	}
	NSControlStateValue v = (st & 2) ? NSControlStateValueOn : NSControlStateValueOff;
	if (it.state != v) {
		it.state = v;
	}
}

// pz_nm_build makes the bar from the rows and installs it. Main thread.
static NSMenu *pz_nm_build(uint32_t gen, NSArray *rows, NSArray **itemsOut, NSMenu **services, NSMenu **windows, NSMenu **help) {
	if (pzTarget == nil) {
		pzTarget = [[PZMenuTarget alloc] init];
	}
	PZMenu *bar = [[PZMenu alloc] initWithTitle:@""];
	bar.pzBar = YES;
	NSMutableArray *items = [NSMutableArray arrayWithCapacity:rows.count];
	NSMutableArray *stack = [NSMutableArray arrayWithObject:bar];
	for (NSUInteger i = 0; i < rows.count; i++) {
		NSArray *r = rows[i];
		int kind = [r[0] intValue], role = [r[1] intValue];
		NSString *title = r[2], *key = r[3];
		NSUInteger mods = [r[4] unsignedIntegerValue];
		unsigned char st = (unsigned char)[r[5] unsignedIntValue];
		NSMenu *cur = stack.lastObject;
		switch (kind) {
		case PZ_SEP:
			[cur addItem:[NSMenuItem separatorItem]];
			[items addObject:[NSNull null]];
			break;
		case PZ_END:
			if (stack.count > 1) {
				[stack removeLastObject];
			}
			[items addObject:[NSNull null]];
			break;
		case PZ_SUB: {
			NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:title action:nil keyEquivalent:@""];
			PZMenu *m = [[PZMenu alloc] initWithTitle:title];
			m.pzPerforms = role == PZ_APP || role == PZ_WINDOW || role == PZ_SERVICES || (stack.count > 1 && ((PZMenu *)cur).pzPerforms);
			// The standard menus are enabled by AppKit (their actions go
			// to the window and the application); the IDE's by the IDE.
			m.autoenablesItems = m.pzPerforms;
			if (!m.pzPerforms) {
				m.delegate = pzTarget;
			}
			it.submenu = m;
			pz_nm_set_state(it, st);
			[cur addItem:it];
			[items addObject:it];
			[stack addObject:m];
			if (role == PZ_SERVICES) *services = m;
			if (role == PZ_WINDOW) *windows = m;
			if (role == PZ_HELP) *help = m;
			break;
		}
		default: {
			NSMenuItem *it = [[NSMenuItem alloc] initWithTitle:title action:pz_role_action(role) keyEquivalent:key];
			it.keyEquivalentModifierMask = key.length > 0 ? mods : 0;
			if (role == PZ_NONE) {
				it.target = pzTarget;
				it.tag = (NSInteger)(((uint64_t)gen << 32) | (uint64_t)i);
			}
			if (@available(macOS 12.0, *)) {
				// Show the keymap's key as it is, not remapped to the
				// keyboard layout: the window matches keys the same way.
				it.allowsAutomaticKeyEquivalentLocalization = NO;
			}
			pz_nm_set_state(it, st);
			[cur addItem:it];
			[items addObject:it];
			break;
		}
		}
	}
	*itemsOut = items;
	return bar;
}

// pz_nm_data copies the rows into Objective-C objects, which the main
// thread can use after the C memory is gone. A string that is not UTF-8
// becomes empty.
static NSArray *pz_nm_data(pz_nm_row *rows, int n) {
	NSMutableArray *data = [NSMutableArray arrayWithCapacity:n];
	for (int i = 0; i < n; i++) {
		pz_nm_row *r = &rows[i];
		NSString *title = [NSString stringWithUTF8String:r->title ? r->title : ""];
		NSString *key = [NSString stringWithUTF8String:r->key ? r->key : ""];
		[data addObject:@[@(r->kind), @(r->role), title ?: @"", key ?: @"", @(r->mods), @(r->state)]];
	}
	return data;
}

static NSData *pz_nm_state_data(pz_nm_row *rows, int n) {
	NSMutableData *st = [NSMutableData dataWithLength:(NSUInteger)n];
	unsigned char *b = st.mutableBytes;
	for (int i = 0; i < n; i++) {
		b[i] = rows[i].state;
	}
	return st;
}

// pz_should_terminate is applicationShouldTerminate: of Gio's application
// delegate, added at run time (Gio does not implement it). Every quit comes
// here: Quit PageZero, Cmd+Q and File > Exit (pz_nm_terminate), Quit in the
// Dock, logout and restart. The answer comes later: the IDE asks about
// unsaved files on its own goroutine, stops VICE and answers with
// pz_nm_reply_terminate; after a yes AppKit ends the process. Nothing here
// waits for Go.
static NSApplicationTerminateReply pz_should_terminate(id self, SEL _cmd, NSApplication *app) {
	if (pzItems == nil) {
		return NSTerminateNow; // no IDE yet
	}
	// The question needs the window: a hidden or minimized one draws nothing.
	if (NSApp.isHidden) {
		[NSApp unhide:nil];
	}
	for (NSWindow *w in NSApp.windows) {
		if (w.isMiniaturized) {
			[w deminiaturize:nil];
		}
	}
	pzNativeTerminate();
	return NSTerminateLater;
}

static void pz_nm_hook_terminate(void) {
	static BOOL done;
	id del = NSApp.delegate;
	if (done || del == nil) {
		return;
	}
	done = YES;
	char types[16];
	snprintf(types, sizeof types, "%s@:@", @encode(NSApplicationTerminateReply));
	class_addMethod([del class], @selector(applicationShouldTerminate:), (IMP)pz_should_terminate, types);
}

// pz_nm_reply_terminate answers the pending request. AppKit waits for the
// answer in a nested run loop; the block is queued for the common modes, so
// it runs there as well as in the default mode.
void pz_nm_reply_terminate(int ok) {
	CFRunLoopRef rl = CFRunLoopGetMain();
	CFRunLoopPerformBlock(rl, kCFRunLoopCommonModes, ^{
		[NSApp replyToApplicationShouldTerminate:ok ? YES : NO];
	});
	CFRunLoopWakeUp(rl);
}

// pz_nm_terminate starts a quit, as Quit in the Dock does.
void pz_nm_terminate(void) {
	CFRunLoopRef rl = CFRunLoopGetMain();
	CFRunLoopPerformBlock(rl, kCFRunLoopCommonModes, ^{
		[NSApp terminate:nil];
	});
	CFRunLoopWakeUp(rl);
}

void pz_nm_install(uint32_t gen, pz_nm_row *rows, int n) {
	@autoreleasepool {
		NSArray *data = pz_nm_data(rows, n);
		NSData *st = pz_nm_state_data(rows, n);
		dispatch_async(dispatch_get_main_queue(), ^{
			NSArray *items = nil;
			NSMenu *services = nil, *windows = nil, *help = nil;
			NSMenu *bar = pz_nm_build(gen, data, &items, &services, &windows, &help);
			[NSApp setMainMenu:bar];
			if (services) [NSApp setServicesMenu:services];
			if (windows) [NSApp setWindowsMenu:windows];
			if (help) [NSApp setHelpMenu:help];
			pzItems = items;
			pzState = st;
			pzGen = gen;
			pz_nm_hook_terminate();
		});
	}
}

void pz_nm_update(uint32_t gen, unsigned char *state, int n) {
	@autoreleasepool {
		NSData *st = [NSData dataWithBytes:state length:(NSUInteger)n];
		dispatch_async(dispatch_get_main_queue(), ^{
			if (gen != pzGen) {
				return;
			}
			pzState = st;
			const unsigned char *b = st.bytes;
			NSUInteger n = MIN(st.length, pzItems.count);
			for (NSUInteger i = 0; i < n; i++) {
				id it = pzItems[i];
				if ([it isKindOfClass:[NSMenuItem class]]) {
					pz_nm_set_state(it, b[i]);
				}
			}
		});
	}
}

static void pz_nm_dump(NSMenu *m, int depth, NSMutableString *dump) {
	for (NSMenuItem *it in m.itemArray) {
		if (it.isSeparatorItem) {
			[dump appendFormat:@"%d\t-\n", depth];
			continue;
		}
		NSMutableString *codes = [NSMutableString string];
		for (NSUInteger k = 0; k < it.keyEquivalent.length; k++) {
			[codes appendFormat:@"%04X", [it.keyEquivalent characterAtIndex:k]];
		}
		[dump appendFormat:@"%d\t%@\t%@\t%lu\t%d\t%d\n", depth, it.title, codes,
			(unsigned long)it.keyEquivalentModifierMask, it.enabled ? 1 : 0, it.state == NSControlStateValueOn ? 1 : 0];
		if (it.submenu) {
			pz_nm_dump(it.submenu, depth + 1, dump);
		}
	}
}

// pz_nm_probe builds the bar of the rows without installing it. It writes
// one line per item to out (depth, title, key equivalent as hex code
// points, modifier mask, enabled, checked; tab-separated) and reports
// whether the bar acts on the key chars with the modifiers (1) or leaves it
// to the window (0), -1 without a key. For tests.
int pz_nm_probe(pz_nm_row *rows, int n, const char *chars, unsigned long mods, char *out, int outLen) {
	@autoreleasepool {
		[NSApplication sharedApplication]; // a menu sends its actions through NSApp
		NSArray *items = nil;
		NSMenu *services = nil, *windows = nil, *help = nil;
		NSMenu *bar = pz_nm_build(1, pz_nm_data(rows, n), &items, &services, &windows, &help);
		pzGen = 1; // test processes only: no bar is installed there
		pzState = pz_nm_state_data(rows, n);
		NSMutableString *dump = [NSMutableString string];
		pz_nm_dump(bar, 0, dump);
		snprintf(out, (size_t)outLen, "%s", dump.UTF8String);
		if (chars == NULL || chars[0] == 0) {
			return -1;
		}
		NSString *c = [NSString stringWithUTF8String:chars];
		NSEvent *ev = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:mods
			timestamp:0 windowNumber:0 context:nil characters:c charactersIgnoringModifiers:c isARepeat:NO keyCode:0];
		return [bar performKeyEquivalent:ev] ? 1 : 0;
	}
}
