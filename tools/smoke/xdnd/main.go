//go:build linux && cgo

// Command xdnd is a tiny XDND (version 5) drag source for the smoke harness:
// it drops files on a window of the X server and reports whether the target
// accepted and finished the drop.
//
//	xdnd -window 0x1400003 /path/a.asm /path/folder
//
// It does what a file manager does after a drag: sends XdndEnter,
// XdndPosition and XdndDrop (to the XdndProxy window when the target names
// one), owns XdndSelection and answers the target's request for
// text/uri-list. Exit status 0: the target said it accepted the drop.
package main

/*
#cgo LDFLAGS: -lX11

#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <stdlib.h>
#include <string.h>
#include <sys/select.h>
#include <sys/time.h>

typedef struct {
	Display *dpy;
	Window win;
	Atom aware, proxy, enter, position, status, leave, drop, finished;
	Atom selection, uriList, actionCopy, targets;
} src;

static Window resolve_target(src *s, Window top, long *version) {
	Atom type;
	int fmt;
	unsigned long n, after;
	unsigned char *data = NULL;
	Window dest = top;
	*version = 0;
	if (XGetWindowProperty(s->dpy, top, s->proxy, 0, 1, False, XA_WINDOW, &type, &fmt, &n, &after, &data) == Success && data != NULL) {
		if (type == XA_WINDOW && fmt == 32 && n == 1) {
			dest = *(Window *)data;
		}
		XFree(data);
		data = NULL;
	}
	if (XGetWindowProperty(s->dpy, dest, s->aware, 0, 1, False, XA_ATOM, &type, &fmt, &n, &after, &data) == Success && data != NULL) {
		if (type == XA_ATOM && fmt == 32 && n == 1) {
			*version = *(long *)data;
		}
		XFree(data);
	}
	return *version >= 3 ? dest : 0;
}

static void send(src *s, Window dest, Atom type, long a, long b, long c, long d) {
	XEvent m;
	memset(&m, 0, sizeof m);
	m.xclient.type = ClientMessage;
	m.xclient.window = dest;
	m.xclient.message_type = type;
	m.xclient.format = 32;
	m.xclient.data.l[0] = (long)s->win;
	m.xclient.data.l[1] = a;
	m.xclient.data.l[2] = b;
	m.xclient.data.l[3] = c;
	m.xclient.data.l[4] = d;
	XSendEvent(s->dpy, dest, False, NoEventMask, &m);
	XFlush(s->dpy);
}

// wait_msg waits up to ms milliseconds for a ClientMessage of the type, and
// serves selection requests meanwhile. It returns 1 and the message.
static int wait_msg(src *s, Atom type, const char *uris, int ms, XClientMessageEvent *out) {
	struct timeval end, now;
	gettimeofday(&end, NULL);
	end.tv_sec += ms / 1000;
	end.tv_usec += (ms % 1000) * 1000;
	for (;;) {
		while (XPending(s->dpy)) {
			XEvent ev;
			XNextEvent(s->dpy, &ev);
			if (ev.type == SelectionRequest) {
				XSelectionRequestEvent *r = &ev.xselectionrequest;
				XSelectionEvent n;
				memset(&n, 0, sizeof n);
				n.type = SelectionNotify;
				n.display = r->display;
				n.requestor = r->requestor;
				n.selection = r->selection;
				n.target = r->target;
				n.time = r->time;
				n.property = None;
				if (r->target == s->uriList) {
					XChangeProperty(s->dpy, r->requestor, r->property, s->uriList, 8, PropModeReplace,
					                (const unsigned char *)uris, (int)strlen(uris));
					n.property = r->property;
				} else if (r->target == s->targets) {
					Atom t[2] = {s->targets, s->uriList};
					XChangeProperty(s->dpy, r->requestor, r->property, XA_ATOM, 32, PropModeReplace, (unsigned char *)t, 2);
					n.property = r->property;
				}
				XSendEvent(s->dpy, r->requestor, False, NoEventMask, (XEvent *)&n);
				XFlush(s->dpy);
			} else if (ev.type == ClientMessage && ev.xclient.message_type == type) {
				*out = ev.xclient;
				return 1;
			}
		}
		gettimeofday(&now, NULL);
		if (now.tv_sec > end.tv_sec || (now.tv_sec == end.tv_sec && now.tv_usec >= end.tv_usec)) {
			return 0;
		}
		fd_set fds;
		FD_ZERO(&fds);
		FD_SET(ConnectionNumber(s->dpy), &fds);
		struct timeval tv = {0, 50000};
		select(ConnectionNumber(s->dpy) + 1, &fds, NULL, NULL, &tv);
	}
}

// do_drop returns 0 on a finished and accepted drop, else a step number.
static int do_drop(unsigned long top, const char *uris, int x, int y) {
	src s;
	memset(&s, 0, sizeof s);
	s.dpy = XOpenDisplay(NULL);
	if (s.dpy == NULL) {
		return 90;
	}
	Display *d = s.dpy;
	s.aware = XInternAtom(d, "XdndAware", False);
	s.proxy = XInternAtom(d, "XdndProxy", False);
	s.enter = XInternAtom(d, "XdndEnter", False);
	s.position = XInternAtom(d, "XdndPosition", False);
	s.status = XInternAtom(d, "XdndStatus", False);
	s.leave = XInternAtom(d, "XdndLeave", False);
	s.drop = XInternAtom(d, "XdndDrop", False);
	s.finished = XInternAtom(d, "XdndFinished", False);
	s.selection = XInternAtom(d, "XdndSelection", False);
	s.uriList = XInternAtom(d, "text/uri-list", False);
	s.actionCopy = XInternAtom(d, "XdndActionCopy", False);
	s.targets = XInternAtom(d, "TARGETS", False);

	s.win = XCreateSimpleWindow(d, DefaultRootWindow(d), 0, 0, 1, 1, 0, 0, 0);
	XSetSelectionOwner(d, s.selection, s.win, CurrentTime);
	XSync(d, False);
	if (XGetSelectionOwner(d, s.selection) != s.win) {
		return 91;
	}
	long ver;
	Window dest = resolve_target(&s, (Window)top, &ver);
	if (dest == 0) {
		return 92; // the window is not an XDND target
	}
	long v = ver < 5 ? ver : 5;
	send(&s, dest, s.enter, v << 24, s.uriList, 0, 0);
	XClientMessageEvent st;
	long pos = ((long)x << 16) | (long)y;
	int accepted = 0;
	// The target may answer late; ask again a few times like a moving pointer.
	for (int i = 0; i < 10 && !accepted; i++) {
		send(&s, dest, s.position, 0, pos, CurrentTime, s.actionCopy);
		if (wait_msg(&s, s.status, uris, 300, &st)) {
			accepted = (int)(st.data.l[1] & 1);
			if (!accepted) {
				return 93; // the target refuses text/uri-list
			}
		}
	}
	if (!accepted) {
		return 94; // no XdndStatus at all
	}
	send(&s, dest, s.drop, 0, CurrentTime, 0, 0);
	XClientMessageEvent fin;
	if (!wait_msg(&s, s.finished, uris, 5000, &fin)) {
		return 95; // no XdndFinished
	}
	if (v >= 5 && !(fin.data.l[1] & 1)) {
		return 96; // finished, but the target says it did not take the drop
	}
	XDestroyWindow(d, s.win);
	XCloseDisplay(d);
	return 0;
}
*/
import "C"

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unsafe"
)

func main() {
	win := flag.String("window", "", "window ID of the target (0x... or decimal)")
	x := flag.Int("x", 400, "drop position x in root coordinates")
	y := flag.Int("y", 300, "drop position y in root coordinates")
	flag.Parse()
	id, err := strconv.ParseUint(*win, 0, 64)
	if err != nil || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: xdnd -window ID path...")
		os.Exit(2)
	}
	var b strings.Builder
	for _, p := range flag.Args() {
		u := url.URL{Scheme: "file", Path: p}
		b.WriteString(u.String() + "\r\n")
	}
	c := C.CString(b.String())
	defer C.free(unsafe.Pointer(c))
	if r := C.do_drop(C.ulong(id), c, C.int(*x), C.int(*y)); r != 0 {
		fmt.Fprintf(os.Stderr, "xdnd: drop failed at step %d\n", int(r))
		os.Exit(int(r))
	}
}
