//go:build cgo

package audio

/*
#cgo CFLAGS: -std=gnu11 -O2 -DNDEBUG
#cgo linux LDFLAGS: -ldl -lpthread -lm
#include <stdlib.h>
#include "pzaudio.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"
)

// Version returns the version of the vendored miniaudio.
func Version() string { return C.GoString(C.pz_audio_version()) }

// Available reports whether a Device can be made (true in a cgo build).
func Available() bool { return true }

// Device is a ring buffer with an output behind it. Write, Free, Buffered
// and Clear are for one writer goroutine; Start, Pause and Stop may come from
// another, one at a time.
type Device struct {
	cfg Config

	mu sync.Mutex // guards p against Close
	p  *C.pz_audio
}

// New makes a Device. It opens nothing: see Start.
func New(cfg Config) (*Device, error) {
	cfg, err := cfg.withDefaults()
	if err != nil {
		return nil, err
	}
	p := C.pz_audio_new(C.int(cfg.Channels), C.int(cfg.SampleRate), C.int(cfg.RingFrames))
	if p == nil {
		return nil, errors.New("audio: cannot allocate the ring buffer")
	}
	d := &Device{cfg: cfg, p: p}
	runtime.SetFinalizer(d, func(d *Device) { d.Close() })
	return d, nil
}

// SampleRate in Hz.
func (d *Device) SampleRate() int { return d.cfg.SampleRate }

// Channels is 1 or 2.
func (d *Device) Channels() int { return d.cfg.Channels }

// BufferMs is the device's own buffer in milliseconds.
func (d *Device) BufferMs() int { return d.cfg.BufferMs }

var errClosed = errors.New("audio: the device is closed")

// Start opens the output if it is not open and starts pulling from the ring.
// It can take some tens of milliseconds.
func (d *Device) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p == nil {
		return errClosed
	}
	var msg [256]C.char
	if rc := C.pz_audio_start(d.p, C.int(d.cfg.Backend), C.int(d.cfg.BufferMs), &msg[0], C.int(len(msg))); rc != 0 {
		return fmt.Errorf("audio: %s", C.GoString(&msg[0]))
	}
	return nil
}

// Pause stops pulling but keeps the output open, for a quick Start.
func (d *Device) Pause() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p != nil {
		C.pz_audio_pause(d.p)
	}
}

// Stop stops pulling and closes the output: no audio thread is left. The
// ring keeps its samples; call Clear to drop them.
func (d *Device) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p != nil {
		C.pz_audio_stop(d.p)
	}
}

// Close stops the output and frees the ring. The Device is unusable
// afterwards.
func (d *Device) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p != nil {
		C.pz_audio_delete(d.p)
		d.p = nil
		runtime.SetFinalizer(d, nil)
	}
}

// Write copies samples into the ring without blocking and returns how many it
// took (a multiple of Channels); the rest did not fit.
func (d *Device) Write(samples []int16) int {
	if len(samples) == 0 {
		return 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p == nil {
		return 0
	}
	return int(C.pz_audio_write(d.p, (*C.short)(unsafe.Pointer(&samples[0])), C.int(len(samples))))
}

// Free is the number of samples Write can take now.
func (d *Device) Free() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p == nil {
		return 0
	}
	return int(C.pz_audio_free(d.p))
}

// Buffered is the number of samples waiting in the ring.
func (d *Device) Buffered() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p == nil {
		return 0
	}
	return int(C.pz_audio_buffered(d.p))
}

// Clear drops the samples waiting in the ring. While the output runs the drop
// happens at its next callback.
func (d *Device) Clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p != nil {
		C.pz_audio_clear(d.p)
	}
}

// Underruns counts the callbacks since the last Start that found the ring
// short of samples.
func (d *Device) Underruns() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p == nil {
		return 0
	}
	return int(C.pz_audio_underruns(d.p))
}

// Running reports whether the output is pulling from the ring.
func (d *Device) Running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.p != nil && C.pz_audio_running(d.p) != 0
}

// readForTest does what the output callback does, without an output.
func (d *Device) readForTest(out []int16) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.p == nil || len(out) == 0 {
		return 0
	}
	return int(C.pz_audio_read_for_test(d.p, (*C.short)(unsafe.Pointer(&out[0])), C.int(len(out))))
}
