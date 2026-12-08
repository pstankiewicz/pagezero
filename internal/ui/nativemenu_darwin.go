//go:build darwin && !ios

package ui

/*
#cgo CFLAGS: -Werror -xobjective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include "nativemenu_darwin.h"
*/
import "C"

import (
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"
)

// darwinMenu installs the rows as the application's NSMenu bar.
type darwinMenu struct{}

// nativeMenuListen returns the backend once the window's NSView exists: the
// application runs and owns a menu bar.
func nativeMenuListen(ev event.Event) nmBackend {
	if v, ok := ev.(app.AppKitViewEvent); ok && v.View != 0 {
		return darwinMenu{}
	}
	return nil
}

// cRows copies rows into C memory; free releases it.
func cRows(rows []nmRow, state []byte) (p *C.pz_nm_row, free func()) {
	n := len(rows)
	size := C.size_t(n) * C.size_t(unsafe.Sizeof(C.pz_nm_row{}))
	p = (*C.pz_nm_row)(C.calloc(1, max(size, 1)))
	cs := unsafe.Slice(p, n)
	var strs []*C.char
	for i, r := range rows {
		t, k := C.CString(r.title), C.CString(r.key)
		strs = append(strs, t, k)
		var st byte
		if i < len(state) {
			st = state[i]
		}
		cs[i] = C.pz_nm_row{kind: C.int(r.kind), role: C.int(r.role),
			title: t, key: k, mods: C.ulong(r.mods), state: C.uchar(st)}
	}
	return p, func() {
		for _, s := range strs {
			C.free(unsafe.Pointer(s))
		}
		C.free(unsafe.Pointer(p))
	}
}

func (darwinMenu) install(gen uint32, rows []nmRow, state []byte) {
	p, free := cRows(rows, state)
	defer free()
	C.pz_nm_install(C.uint32_t(gen), p, C.int(len(rows)))
}

func (darwinMenu) update(gen uint32, state []byte) {
	if len(state) == 0 {
		return
	}
	C.pz_nm_update(C.uint32_t(gen), (*C.uchar)(unsafe.Pointer(&state[0])), C.int(len(state)))
}

// nmProbe builds the NSMenu bar of rows without installing it. It returns
// the menus as text (see pz_nm_probe) and whether the bar acts on the key
// chars with the modifier mask (-1 without a key). For tests.
func nmProbe(rows []nmRow, state []byte, chars string, mods uint) (string, int) {
	p, free := cRows(rows, state)
	defer free()
	cc := C.CString(chars)
	defer C.free(unsafe.Pointer(cc))
	buf := make([]byte, 1<<18)
	r := C.pz_nm_probe(p, C.int(len(rows)), cc, C.ulong(mods), (*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)))
	return C.GoString((*C.char)(unsafe.Pointer(&buf[0]))), int(r)
}

//export pzNativeMenuAction
func pzNativeMenuAction(tag C.uint64_t) {
	if q := nmSink.Load(); q != nil {
		q.push(uint64(tag))
	}
}

func (darwinMenu) replyTerminate(ok bool) {
	v := 0
	if ok {
		v = 1
	}
	C.pz_nm_reply_terminate(C.int(v))
}

func (darwinMenu) terminate() { C.pz_nm_terminate() }

// pzNativeTerminate is called on the main thread when macOS asks to quit.
// Like the others it only queues and never blocks.
//
//export pzNativeTerminate
func pzNativeTerminate() {
	if q := nmSink.Load(); q != nil {
		q.push(nmTerminateTag)
	}
}

//export pzNativeMenuOpened
func pzNativeMenuOpened() {
	if q := nmSink.Load(); q != nil {
		q.poke()
	}
}
