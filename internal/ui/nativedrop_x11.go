//go:build linux && !android && !nox11 && cgo

package ui

/*
#cgo LDFLAGS: -lX11

#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <errno.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

// XDND (version 5) target on its own connection to the X server.
//
// Gio owns the window and its event loop, and a ClientMessage that is sent
// without an event mask goes to the client that created the window, so the
// drop messages would never reach us on Gio's connection. The XDND spec has
// a way out: XdndProxy. The Gio window gets XdndAware and an XdndProxy that
// names a window of this connection; the source sends all XDND messages to
// that window (it must point to itself with XdndProxy too). Nothing is mapped
// and the pointer events of the real window are not touched.

#define PZ_URI_CAP (256 * 1024)

typedef struct {
	Display *dpy;
	Window top, proxy, source;
	Atom aware, proxyAtom, enter, position, status, leave, drop, finished;
	Atom selection, typeList, uriList, actionCopy, prop, incr;
	long version;
	int accept;
	int wake[2]; // pipe: a byte written to wake[1] ends the loop
} pz_x11;

static int (*pz_prev_handler)(Display *, XErrorEvent *);
static pz_x11 *pz_all; // the one drop target; its connection's errors are ignored

// pz_error ignores the protocol errors of our connection (a source window that
// vanished in the middle of a drag) and leaves the others to the old handler.
static int pz_error(Display *d, XErrorEvent *e) {
	if (pz_all != NULL && d == pz_all->dpy) {
		return 0;
	}
	if (pz_prev_handler != NULL) {
		return pz_prev_handler(d, e);
	}
	return 0;
}

static pz_x11 *pz_x11_open(void *gioDisplay, unsigned long top) {
	pz_x11 *h = calloc(1, sizeof *h);
	if (h == NULL) {
		return NULL;
	}
	h->dpy = XOpenDisplay(gioDisplay != NULL ? XDisplayString((Display *)gioDisplay) : NULL);
	if (h->dpy == NULL) {
		free(h);
		return NULL;
	}
	if (pipe(h->wake) != 0) {
		XCloseDisplay(h->dpy);
		free(h);
		return NULL;
	}
	Display *d = h->dpy;
	h->top = top;
	h->aware = XInternAtom(d, "XdndAware", False);
	h->proxyAtom = XInternAtom(d, "XdndProxy", False);
	h->enter = XInternAtom(d, "XdndEnter", False);
	h->position = XInternAtom(d, "XdndPosition", False);
	h->status = XInternAtom(d, "XdndStatus", False);
	h->leave = XInternAtom(d, "XdndLeave", False);
	h->drop = XInternAtom(d, "XdndDrop", False);
	h->finished = XInternAtom(d, "XdndFinished", False);
	h->selection = XInternAtom(d, "XdndSelection", False);
	h->typeList = XInternAtom(d, "XdndTypeList", False);
	h->uriList = XInternAtom(d, "text/uri-list", False);
	h->actionCopy = XInternAtom(d, "XdndActionCopy", False);
	h->prop = XInternAtom(d, "PAGEZERO_XDND", False);
	h->incr = XInternAtom(d, "INCR", False);

	pz_all = h;
	pz_prev_handler = XSetErrorHandler(pz_error);

	h->proxy = XCreateSimpleWindow(d, DefaultRootWindow(d), -10, -10, 1, 1, 0, 0, 0);
	long ver = 5;
	Window self = h->proxy;
	XChangeProperty(d, h->proxy, h->aware, XA_ATOM, 32, PropModeReplace, (unsigned char *)&ver, 1);
	XChangeProperty(d, h->proxy, h->proxyAtom, XA_WINDOW, 32, PropModeReplace, (unsigned char *)&self, 1);
	XChangeProperty(d, h->top, h->aware, XA_ATOM, 32, PropModeReplace, (unsigned char *)&ver, 1);
	XChangeProperty(d, h->top, h->proxyAtom, XA_WINDOW, 32, PropModeReplace, (unsigned char *)&self, 1);
	XSync(d, False);
	return h;
}

static void pz_x11_stop(pz_x11 *h) {
	char c = 1;
	if (write(h->wake[1], &c, 1) < 0) {
		// the loop also ends when the connection breaks
	}
}

static void pz_x11_close(pz_x11 *h) {
	if (pz_all == h) {
		pz_all = NULL;
	}
	XCloseDisplay(h->dpy);
	close(h->wake[0]);
	close(h->wake[1]);
	free(h);
}

static void pz_send(pz_x11 *h, Atom type, long l1, long l2, long l4) {
	XEvent m;
	memset(&m, 0, sizeof m);
	m.xclient.type = ClientMessage;
	m.xclient.window = h->source;
	m.xclient.message_type = type;
	m.xclient.format = 32;
	m.xclient.data.l[0] = (long)h->proxy;
	m.xclient.data.l[1] = l1;
	m.xclient.data.l[2] = l2;
	m.xclient.data.l[4] = l4;
	XSendEvent(h->dpy, h->source, False, NoEventMask, &m);
	XFlush(h->dpy);
}

static void pz_finish(pz_x11 *h, int ok) {
	pz_send(h, h->finished, ok ? 1 : 0, ok ? (long)h->actionCopy : 0, 0);
	h->source = 0;
	h->accept = 0;
}

// pz_offers_uris reads the types the source offers: three in the message, or
// a list in the XdndTypeList property of the source when there are more.
static int pz_offers_uris(pz_x11 *h, XClientMessageEvent *c) {
	if (!(c->data.l[1] & 1)) {
		for (int i = 2; i < 5; i++) {
			if ((Atom)c->data.l[i] == h->uriList) {
				return 1;
			}
		}
		return 0;
	}
	Atom type;
	int fmt;
	unsigned long n, after;
	unsigned char *data = NULL;
	if (XGetWindowProperty(h->dpy, (Window)c->data.l[0], h->typeList, 0, 256, False, XA_ATOM,
	                       &type, &fmt, &n, &after, &data) != Success || data == NULL) {
		return 0;
	}
	int found = 0;
	if (type == XA_ATOM && fmt == 32) {
		long *l = (long *)data;
		for (unsigned long i = 0; i < n; i++) {
			if ((Atom)l[i] == h->uriList) {
				found = 1;
				break;
			}
		}
	}
	XFree(data);
	return found;
}

// pz_x11_next handles events until a drop is complete. It returns 1 with the
// text/uri-list in out (NUL terminated) and -1 when the target is stopped or
// the connection breaks. It sleeps in poll on the connection and on the wake
// pipe, with no timeout: an idle program has no wakeups from here.
static int pz_x11_next(pz_x11 *h, char *out, int cap) {
	Display *d = h->dpy;
	for (;;) {
		while (XPending(d) == 0) {
			struct pollfd p[2] = {{ConnectionNumber(d), POLLIN, 0}, {h->wake[0], POLLIN, 0}};
			int r = poll(p, 2, -1);
			if (r < 0 && errno != EINTR) {
				return -1;
			}
			if (r > 0 && (p[1].revents != 0 || (p[0].revents & (POLLERR | POLLHUP | POLLNVAL)))) {
				return -1;
			}
		}
		XEvent ev;
		XNextEvent(d, &ev);
		if (ev.type == ClientMessage) {
			XClientMessageEvent *c = &ev.xclient;
			Atom t = c->message_type;
			if (c->format != 32) {
				continue;
			}
			if (t == h->enter) {
				h->source = (Window)c->data.l[0];
				h->version = (c->data.l[1] >> 24) & 0xff;
				h->accept = h->version >= 3 && pz_offers_uris(h, c);
			} else if (t == h->position) {
				if ((Window)c->data.l[0] == h->source) {
					pz_send(h, h->status, h->accept ? 1 : 0, 0, h->accept ? (long)h->actionCopy : 0);
				}
			} else if (t == h->leave) {
				if ((Window)c->data.l[0] == h->source) {
					h->source = 0;
					h->accept = 0;
				}
			} else if (t == h->drop) {
				if ((Window)c->data.l[0] != h->source) {
					continue;
				}
				if (!h->accept) {
					pz_finish(h, 0);
					continue;
				}
				Time when = h->version >= 1 ? (Time)c->data.l[2] : CurrentTime;
				XConvertSelection(d, h->selection, h->uriList, h->prop, h->proxy, when);
				XFlush(d);
			}
		} else if (ev.type == SelectionNotify) {
			XSelectionEvent *s = &ev.xselection;
			if (s->requestor != h->proxy || s->selection != h->selection || h->source == 0) {
				continue;
			}
			if (s->property == None) {
				pz_finish(h, 0);
				continue;
			}
			Atom type;
			int fmt;
			unsigned long n = 0, after = 0;
			unsigned char *data = NULL;
			int r = XGetWindowProperty(d, h->proxy, h->prop, 0, (cap - 1) / 4, False, AnyPropertyType,
			                           &type, &fmt, &n, &after, &data);
			int ok = r == Success && data != NULL && fmt == 8 && type != h->incr && after == 0 && n < (unsigned long)cap;
			if (ok) {
				memcpy(out, data, n);
				out[n] = 0;
			}
			if (data != NULL) {
				XFree(data);
			}
			XDeleteProperty(d, h->proxy, h->prop);
			pz_finish(h, ok);
			if (ok) {
				return 1;
			}
		}
	}
}
*/
import "C"

import (
	"sync"
	"unsafe"

	"gioui.org/app"
)

var x11Drop struct {
	mu  sync.Mutex
	top uintptr
	h   *C.pz_x11
}

// x11DropListen starts the XDND target when the X11 view event arrives and
// stops it when the window goes.
func x11DropListen(v app.X11ViewEvent, deliver func([]string)) {
	x11Drop.mu.Lock()
	defer x11Drop.mu.Unlock()
	if !v.Valid() {
		x11Stop()
		return
	}
	if x11Drop.h != nil && x11Drop.top == v.Window {
		return
	}
	x11Stop()
	h := C.pz_x11_open(v.Display, C.ulong(v.Window))
	if h == nil {
		return // no second connection to the X server: no drops
	}
	x11Drop.h, x11Drop.top = h, v.Window
	go x11Loop(h, deliver)
}

// x11Stop asks the loop of the current target to end; the loop closes the
// connection. The caller holds x11Drop.mu.
func x11Stop() {
	if x11Drop.h != nil {
		C.pz_x11_stop(x11Drop.h)
		x11Drop.h, x11Drop.top = nil, 0
	}
}

// x11Loop reads drops of one target until it is stopped.
func x11Loop(h *C.pz_x11, deliver func([]string)) {
	defer C.pz_x11_close(h)
	buf := (*C.char)(C.malloc(C.PZ_URI_CAP))
	defer C.free(unsafe.Pointer(buf))
	for {
		switch C.pz_x11_next(h, buf, C.PZ_URI_CAP) {
		case 1:
			if paths := parseURIList(C.GoString(buf)); len(paths) > 0 {
				deliver(paths)
			}
		default:
			return
		}
	}
}
