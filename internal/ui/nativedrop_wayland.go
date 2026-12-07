//go:build linux && !android && !nowayland && cgo

package ui

/*
#cgo pkg-config: wayland-client

#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <wayland-client.h>

// A drop target for Wayland on a second event queue of Gio's wl_display.
//
// Gio keeps its seat and data device private. This code makes its own
// wl_registry, wl_seat and wl_data_device on a separate wl_event_queue (the
// registry is made through a proxy wrapper that has the queue, so everything
// bound from it is on that queue and Gio's dispatching never sees these
// events). The queue is read with the multi-thread protocol of libwayland
// (prepare_read_queue, read_events), so it coexists with Gio's own loop on the
// default queue. It sleeps in poll on the display fd and on a wake pipe, with
// no timeout. A drop is accepted for "text/uri-list" with the copy action; the
// list is read from a pipe with a time limit and a size cap.

#define PZ_URI_CAP (256 * 1024)
#define PZ_READ_MS 1000

typedef struct pz_offer {
	struct wl_data_offer *offer;
	int uris;
	uint32_t action; // the action the compositor chose (0 when none yet)
} pz_offer;

typedef struct {
	struct wl_display *dpy;
	struct wl_event_queue *q;
	struct wl_registry *reg;
	struct wl_seat *seat;
	struct wl_data_device_manager *mgr;
	struct wl_data_device *dev;
	unsigned int mgrVersion;
	pz_offer *cur;      // offer of the drag over the window
	int accepted;       // the current offer was accepted
	char *out;          // where a finished drop is written
	int outCap, outLen; // size of out, length of the text
	int ready;          // a drop is in out
	int wake[2];
} pz_wl;

// ---- data offer ----

static void offer_offer(void *data, struct wl_data_offer *o, const char *mime) {
	pz_offer *p = data;
	if (strcmp(mime, "text/uri-list") == 0) {
		p->uris = 1;
	}
}
static void offer_source_actions(void *data, struct wl_data_offer *o, uint32_t a) {}
static void offer_action(void *data, struct wl_data_offer *o, uint32_t a) {
	((pz_offer *)data)->action = a;
}
static const struct wl_data_offer_listener offer_listener = {offer_offer, offer_source_actions, offer_action};

static void pz_drop_offer(pz_offer *p) {
	if (p == NULL) {
		return;
	}
	wl_data_offer_destroy(p->offer);
	free(p);
}

// ---- data device ----

static void dev_data_offer(void *data, struct wl_data_device *d, struct wl_data_offer *o) {
	pz_offer *p = calloc(1, sizeof *p);
	if (p == NULL) {
		wl_data_offer_destroy(o);
		return;
	}
	p->offer = o;
	wl_data_offer_add_listener(o, &offer_listener, p);
}

static void dev_enter(void *data, struct wl_data_device *d, uint32_t serial, struct wl_surface *s,
                      wl_fixed_t x, wl_fixed_t y, struct wl_data_offer *o) {
	pz_wl *h = data;
	pz_drop_offer(h->cur);
	h->cur = NULL;
	h->accepted = 0;
	if (o == NULL) {
		return;
	}
	pz_offer *p = wl_data_offer_get_user_data(o);
	h->cur = p;
	if (p->uris) {
		wl_data_offer_accept(o, serial, "text/uri-list");
		if (h->mgrVersion >= 3) {
			wl_data_offer_set_actions(o, WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY, WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY);
		}
		h->accepted = 1;
	} else {
		wl_data_offer_accept(o, serial, NULL);
	}
}

static void dev_leave(void *data, struct wl_data_device *d) {
	pz_wl *h = data;
	pz_drop_offer(h->cur);
	h->cur = NULL;
	h->accepted = 0;
}

static void dev_motion(void *data, struct wl_data_device *d, uint32_t t, wl_fixed_t x, wl_fixed_t y) {}

// dev_drop reads the list of files from the offer. It runs in the dispatch of
// our queue, in the thread of the loop.
static void dev_drop(void *data, struct wl_data_device *d) {
	pz_wl *h = data;
	pz_offer *p = h->cur;
	if (p == NULL || !h->accepted) {
		return;
	}
	int fds[2];
	if (pipe(fds) != 0) {
		return;
	}
	wl_data_offer_receive(p->offer, "text/uri-list", fds[1]);
	close(fds[1]);
	wl_display_flush(h->dpy);
	int n = 0, ok = 1;
	for (;;) {
		struct pollfd pf = {fds[0], POLLIN, 0};
		int r = poll(&pf, 1, PZ_READ_MS);
		if (r < 0 && errno == EINTR) {
			continue;
		}
		if (r <= 0) {
			ok = 0; // the source did not answer in time
			break;
		}
		ssize_t k = read(fds[0], h->out + n, h->outCap - 1 - n);
		if (k < 0 && errno == EINTR) {
			continue;
		}
		if (k < 0) {
			ok = 0;
			break;
		}
		if (k == 0) {
			break;
		}
		n += (int)k;
		if (n >= h->outCap - 1) {
			ok = 0; // too long: drop it
			break;
		}
	}
	close(fds[0]);
	// finish is a protocol error (and the connection is Gio's too) unless an
	// action was chosen, so it is sent only then.
	if (h->mgrVersion >= 3 && p->action == WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY) {
		wl_data_offer_finish(p->offer);
	}
	pz_drop_offer(p);
	h->cur = NULL;
	h->accepted = 0;
	if (ok && n > 0) {
		h->out[n] = 0;
		h->outLen = n;
		h->ready = 1;
	}
}

// dev_selection drops the clipboard offers: PageZero has no use for them here.
static void dev_selection(void *data, struct wl_data_device *d, struct wl_data_offer *o) {
	if (o != NULL) {
		pz_drop_offer(wl_data_offer_get_user_data(o));
	}
}

static const struct wl_data_device_listener dev_listener = {dev_data_offer, dev_enter, dev_leave, dev_motion, dev_drop, dev_selection};

// ---- registry ----

static void reg_global(void *data, struct wl_registry *r, uint32_t name, const char *iface, uint32_t ver) {
	pz_wl *h = data;
	if (strcmp(iface, "wl_seat") == 0 && h->seat == NULL) {
		h->seat = wl_registry_bind(r, name, &wl_seat_interface, 1);
	} else if (strcmp(iface, "wl_data_device_manager") == 0 && h->mgr == NULL) {
		h->mgrVersion = ver < 3 ? ver : 3;
		h->mgr = wl_registry_bind(r, name, &wl_data_device_manager_interface, h->mgrVersion);
	}
}
static void reg_remove(void *data, struct wl_registry *r, uint32_t name) {}
static const struct wl_registry_listener reg_listener = {reg_global, reg_remove};

static void pz_wl_close(pz_wl *h) {
	if (h->cur != NULL) {
		pz_drop_offer(h->cur);
	}
	if (h->dev != NULL) {
		if (wl_data_device_get_version(h->dev) >= 2) {
			wl_data_device_release(h->dev);
		} else {
			wl_data_device_destroy(h->dev);
		}
	}
	if (h->mgr != NULL) {
		wl_data_device_manager_destroy(h->mgr);
	}
	if (h->seat != NULL) {
		wl_seat_destroy(h->seat);
	}
	if (h->reg != NULL) {
		wl_registry_destroy(h->reg);
	}
	if (h->dpy != NULL) {
		wl_display_flush(h->dpy);
	}
	if (h->q != NULL) {
		wl_event_queue_destroy(h->q);
	}
	close(h->wake[0]);
	close(h->wake[1]);
	free(h->out);
	free(h);
}

// pz_wl_open binds the seat and the data device manager on a queue of its own.
// It returns NULL when the compositor has no data device or anything fails.
static pz_wl *pz_wl_open(void *display) {
	pz_wl *h = calloc(1, sizeof *h);
	if (h == NULL) {
		return NULL;
	}
	h->dpy = display;
	h->wake[0] = h->wake[1] = -1;
	h->outCap = PZ_URI_CAP;
	h->out = malloc(h->outCap);
	if (h->out == NULL || pipe(h->wake) != 0) {
		if (h->wake[0] >= 0) {
			close(h->wake[0]);
			close(h->wake[1]);
		}
		free(h->out);
		free(h);
		return NULL;
	}
	h->q = wl_display_create_queue(h->dpy);
	struct wl_display *w = wl_proxy_create_wrapper(h->dpy);
	if (h->q == NULL || w == NULL) {
		pz_wl_close(h);
		return NULL;
	}
	wl_proxy_set_queue((struct wl_proxy *)w, h->q);
	h->reg = wl_display_get_registry(w);
	wl_proxy_wrapper_destroy(w);
	if (h->reg == NULL) {
		pz_wl_close(h);
		return NULL;
	}
	wl_registry_add_listener(h->reg, &reg_listener, h);
	if (wl_display_roundtrip_queue(h->dpy, h->q) < 0 || h->seat == NULL || h->mgr == NULL) {
		pz_wl_close(h);
		return NULL;
	}
	h->dev = wl_data_device_manager_get_data_device(h->mgr, h->seat);
	if (h->dev == NULL) {
		pz_wl_close(h);
		return NULL;
	}
	wl_data_device_add_listener(h->dev, &dev_listener, h);
	if (wl_display_roundtrip_queue(h->dpy, h->q) < 0) {
		pz_wl_close(h);
		return NULL;
	}
	return h;
}

static void pz_wl_stop(pz_wl *h) {
	char c = 1;
	if (write(h->wake[1], &c, 1) < 0) {
		// the loop also ends when the connection breaks
	}
}

// pz_wl_next dispatches the queue until a drop is complete: 1 with the
// text/uri-list in *text and its length in *n, -1 when stopped or when the
// connection breaks. It sleeps in poll without a timeout.
static int pz_wl_next(pz_wl *h, char **text, int *n) {
	for (;;) {
		if (h->ready) {
			h->ready = 0;
			*text = h->out;
			*n = h->outLen;
			return 1;
		}
		while (wl_display_prepare_read_queue(h->dpy, h->q) != 0) {
			if (wl_display_dispatch_queue_pending(h->dpy, h->q) < 0) {
				return -1;
			}
			if (h->ready) {
				break;
			}
		}
		if (h->ready) {
			continue; // no read was prepared in that case
		}
		if (wl_display_flush(h->dpy) < 0 && errno != EAGAIN) {
			wl_display_cancel_read(h->dpy);
			return -1;
		}
		struct pollfd p[2] = {{wl_display_get_fd(h->dpy), POLLIN, 0}, {h->wake[0], POLLIN, 0}};
		int r = poll(p, 2, -1);
		int err = errno;
		if (r < 0) {
			wl_display_cancel_read(h->dpy);
			if (err == EINTR) {
				continue;
			}
			return -1;
		}
		if (p[1].revents != 0) {
			wl_display_cancel_read(h->dpy);
			return -1;
		}
		if (p[0].revents & POLLIN) {
			if (wl_display_read_events(h->dpy) < 0) {
				return -1;
			}
		} else {
			wl_display_cancel_read(h->dpy);
			if (p[0].revents & (POLLERR | POLLHUP | POLLNVAL)) {
				return -1;
			}
		}
		if (wl_display_dispatch_queue_pending(h->dpy, h->q) < 0) {
			return -1;
		}
	}
}
*/
import "C"

import (
	"sync"
	"time"
	"unsafe"

	"gioui.org/app"
)

var wlDrop struct {
	mu   sync.Mutex
	disp unsafe.Pointer
	h    *C.pz_wl
	done chan struct{}
}

// wlDropListen starts the Wayland drop target when the view event of a
// Wayland window arrives and stops it, waiting for it, when the window goes
// (the display may be closed right after).
func wlDropListen(v app.WaylandViewEvent, deliver func([]string)) {
	wlDrop.mu.Lock()
	defer wlDrop.mu.Unlock()
	if !v.Valid() {
		wlStop()
		return
	}
	if wlDrop.h != nil && wlDrop.disp == v.Display {
		return
	}
	wlStop()
	h := C.pz_wl_open(v.Display)
	if h == nil {
		return // no data device manager, or the second queue failed: no drops
	}
	wlDrop.h, wlDrop.disp, wlDrop.done = h, v.Display, make(chan struct{})
	go wlLoop(h, deliver, wlDrop.done)
}

// wlStop ends the loop and waits until it has released its objects. The
// caller holds wlDrop.mu.
func wlStop() {
	if wlDrop.h == nil {
		return
	}
	C.pz_wl_stop(wlDrop.h)
	select {
	case <-wlDrop.done:
	case <-time.After(3 * time.Second):
	}
	wlDrop.h, wlDrop.disp, wlDrop.done = nil, nil, nil
}

func wlLoop(h *C.pz_wl, deliver func([]string), done chan struct{}) {
	defer close(done)
	defer C.pz_wl_close(h)
	for {
		var text *C.char
		var n C.int
		if C.pz_wl_next(h, &text, &n) != 1 {
			return
		}
		if paths := parseURIList(C.GoStringN(text, n)); len(paths) > 0 {
			deliver(paths)
		}
	}
}
