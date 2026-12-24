// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd || openbsd) && !nox11

package app

/*
#include <stdlib.h>
#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <X11/Xutil.h>

// pz_cardinals reads n 32-bit CARDINAL values of a window property into out.
// It returns 0 when the property is missing or holds something else.
static int pz_cardinals(Display *dpy, Window w, Atom prop, long n, long *out) {
	Atom type = None;
	int format = 0;
	unsigned long nitems = 0, after = 0;
	unsigned char *data = NULL;
	if (XGetWindowProperty(dpy, w, prop, 0, n, False, XA_CARDINAL, &type, &format, &nitems, &after, &data) != Success) {
		return 0;
	}
	int ok = data != NULL && type == XA_CARDINAL && format == 32 && nitems >= (unsigned long)n;
	if (ok) {
		// Format 32 properties come as longs.
		long *v = (long *)data;
		for (long i = 0; i < n; i++) {
			out[i] = v[i];
		}
	}
	if (data != NULL) {
		XFree(data);
	}
	return ok;
}

static void pz_setPositionHints(XSizeHints *hints, int x, int y) {
	hints->flags |= USPosition | PPosition;
	hints->x = x;
	hints->y = y;
}
*/
import "C"

import (
	"errors"
	"image"
	"os"
	"unsafe"
)

// The window placement of the PageZero patch, see placement.go. Xinerama and
// XRandR are not linked, so the work area is the one _NET_WORKAREA gives for
// all monitors together, or the root window.

func init() {
	workAreasFn = x11WorkAreas
}

var x11InitErr error

// x11Init makes Xlib thread safe once, before any other Xlib call.
func x11Init() error {
	x11Threads.Do(func() {
		if C.XInitThreads() == 0 {
			x11InitErr = errors.New("x11: threads init failed")
		}
		C.XrmInitialize()
	})
	return x11InitErr
}

func x11WorkAreas() []image.Rectangle {
	if wlDriver != nil && os.Getenv("WAYLAND_DISPLAY") != "" {
		// The Wayland driver is tried first, and it cannot place windows.
		return nil
	}
	if x11Init() != nil {
		return nil
	}
	dpy := C.XOpenDisplay(nil)
	if dpy == nil {
		return nil
	}
	defer C.XCloseDisplay(dpy)
	if a := x11WorkArea(dpy); !a.Empty() {
		return []image.Rectangle{a}
	}
	return nil
}

// x11WorkArea is _NET_WORKAREA of the first desktop within the root window,
// or the root window.
func x11WorkArea(dpy *C.Display) image.Rectangle {
	screen := C.XDefaultScreen(dpy)
	full := image.Rect(0, 0, int(C.XDisplayWidth(dpy, screen)), int(C.XDisplayHeight(dpy, screen)))
	name := C.CString("_NET_WORKAREA")
	defer C.free(unsafe.Pointer(name))
	var v [4]C.long
	if atom := C.XInternAtom(dpy, name, C.True); atom != C.None &&
		C.pz_cardinals(dpy, C.XDefaultRootWindow(dpy), atom, 4, &v[0]) != 0 {
		a := image.Rect(int(v[0]), int(v[1]), int(v[0])+int(v[2]), int(v[1])+int(v[3])).Intersect(full)
		if !a.Empty() {
			return a
		}
	}
	return full
}

// maxFrameExtent bounds a side of the window manager's frame.
const maxFrameExtent = 1024

func (w *x11Window) placement() (Placement, bool) {
	var x, y C.int
	var child C.Window
	if C.XTranslateCoordinates(w.x, w.xw, C.XDefaultRootWindow(w.x), 0, 0, &x, &y, &child) == 0 {
		return Placement{}, false
	}
	var attrs C.XWindowAttributes
	if C.XGetWindowAttributes(w.x, w.xw, &attrs) == 0 {
		return Placement{}, false
	}
	f := image.Rect(int(x), int(y), int(x)+int(attrs.width), int(y)+int(attrs.height))
	if f.Empty() {
		return Placement{}, false
	}
	// The frame of the window manager: left, right, top, bottom.
	var e [4]C.long
	if atom := w.atom("_NET_FRAME_EXTENTS", true); atom != C.None && C.pz_cardinals(w.x, w.xw, atom, 4, &e[0]) != 0 {
		ok := true
		for _, v := range e {
			ok = ok && v >= 0 && v <= maxFrameExtent
		}
		if ok {
			f.Min.X -= int(e[0])
			f.Max.X += int(e[1])
			f.Min.Y -= int(e[2])
			f.Max.Y += int(e[3])
		}
	}
	return Placement{Frame: f, WorkArea: x11WorkArea(w.x)}, true
}

// positionHints adds the position asked for with Position to hints. A
// window manager reads it when the window is mapped; with the default
// NorthWest gravity it puts the frame's top-left corner there.
func positionHints(hints *C.XSizeHints, cnf Config) {
	if cnf.positioned {
		C.pz_setPositionHints(hints, C.int(cnf.position.X), C.int(cnf.position.Y))
	}
}
