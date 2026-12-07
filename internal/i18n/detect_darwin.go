//go:build darwin && cgo

package i18n

/*
#cgo darwin LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <string.h>

// pzPreferredLanguage copies the user's first preferred language (for
// example "pl-PL") into buf. It returns the length, or 0 when there is none.
static int pzPreferredLanguage(char *buf, int size) {
	CFArrayRef langs = CFLocaleCopyPreferredLanguages();
	if (langs == NULL) {
		return 0;
	}
	int n = 0;
	if (CFArrayGetCount(langs) > 0) {
		CFStringRef s = (CFStringRef)CFArrayGetValueAtIndex(langs, 0);
		if (s != NULL && CFStringGetCString(s, buf, size, kCFStringEncodingUTF8)) {
			n = (int)strlen(buf);
		}
	}
	CFRelease(langs);
	return n;
}
*/
import "C"

import "unsafe"

// systemLanguage asks macOS for the first preferred language. An app started
// from Finder has no LANG, so this is the only source there.
func systemLanguage() string {
	var buf [96]C.char
	n := int(C.pzPreferredLanguage((*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf))))
	if n <= 0 || n >= len(buf) {
		return ""
	}
	return cleanTag(C.GoStringN((*C.char)(unsafe.Pointer(&buf[0])), C.int(n)))
}
