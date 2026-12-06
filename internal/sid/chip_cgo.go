//go:build cgo

package sid

/*
#cgo CXXFLAGS: -std=c++17 -O2 -DNDEBUG -fvisibility=hidden
#cgo CXXFLAGS: -I${SRCDIR}/../../third_party/libresidfp/src
#cgo linux LDFLAGS: -lpthread -lm
#cgo windows LDFLAGS: -static -static-libgcc -static-libstdc++
#include <stdlib.h>
#include "pzsid.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime"
)

// Version returns the version of the vendored reSIDfp.
func Version() string { return C.GoString(C.pz_sid_version()) }

// Available reports whether NewChip can make a real chip (true in a cgo
// build).
func Available() bool { return true }

type cgoChip struct {
	p      *C.pz_sid
	settle []int16 // the dropped output of the run after a reset
}

// NewChip makes a reSIDfp chip of the given model. The sampling must be set
// before the chip runs.
func NewChip(m Model) (Chip, error) {
	p := C.pz_sid_create(C.int(m))
	if p == nil {
		return nil, fmt.Errorf("sid: cannot create a %s chip", m)
	}
	c := &cgoChip{p: p}
	// A chip that is dropped without Close does not leak C memory for good.
	runtime.SetFinalizer(c, func(c *cgoChip) { c.Close() })
	return c, nil
}

var errClosed = errors.New("sid: chip is closed")

func (c *cgoChip) SetModel(m Model) error {
	if c.p == nil {
		return errClosed
	}
	if C.pz_sid_set_model(c.p, C.int(m)) == 0 {
		return fmt.Errorf("sid: unknown model %d", m)
	}
	return nil
}

func (c *cgoChip) SetSampling(clockHz float64, method Resample, rateHz float64) error {
	if c.p == nil {
		return errClosed
	}
	var m C.int
	switch method {
	case ResampleSinc:
		m = C.PZ_RESAMPLE_SINC
	case ResampleLinear:
		m = C.PZ_RESAMPLE_DECIMATE
	case ResampleNone:
		m = C.PZ_RESAMPLE_NONE
	default:
		return fmt.Errorf("sid: unknown resampling method %d", method)
	}
	if C.pz_sid_set_sampling(c.p, C.double(clockHz), m, C.double(rateHz)) == 0 {
		return fmt.Errorf("sid: reSIDfp refuses clock %.0f Hz with rate %.0f Hz", clockHz, rateHz)
	}
	return nil
}

func (c *cgoChip) Reset() {
	if c.p != nil {
		C.pz_sid_reset(c.p)
		// Run the envelopes down (see chipSettle); without the sampling set
		// the chip cannot run yet and stays as it is.
		for n := 0; n < chipSettle; n += 0x1000 {
			var err error
			if c.settle, err = c.Clock(min(0x1000, chipSettle-n), c.settle[:0]); err != nil {
				break
			}
		}
	}
}

func (c *cgoChip) Write(reg, v uint8) {
	if c.p != nil {
		C.pz_sid_write(c.p, C.uint(reg), C.uint(v))
	}
}

func (c *cgoChip) Read(reg uint8) uint8 {
	if c.p == nil {
		return 0
	}
	return uint8(C.pz_sid_read(c.p, C.uint(reg)))
}

func (c *cgoChip) Peek(reg uint8) uint8 {
	if c.p == nil {
		return 0
	}
	return uint8(C.pz_sid_peek(c.p, C.uint(reg)))
}

func (c *cgoChip) SetVoiceMute(voice int, mute bool) {
	if c.p == nil {
		return
	}
	var m C.int
	if mute {
		m = 1
	}
	C.pz_sid_set_voice_mute(c.p, C.int(voice), m)
}

func (c *cgoChip) VoiceMuted(voice int) bool {
	return c.p != nil && C.pz_sid_voice_muted(c.p, C.int(voice)) != 0
}

func (c *cgoChip) EnableFilter(on bool) {
	if c.p == nil {
		return
	}
	var v C.int
	if on {
		v = 1
	}
	C.pz_sid_enable_filter(c.p, v)
}

func (c *cgoChip) Clock(cycles int, dst []int16) ([]int16, error) {
	if c.p == nil {
		return dst, errClosed
	}
	if cycles < 0 || cycles > MaxClockCycles {
		return dst, fmt.Errorf("sid: %d cycles in one Clock call (limit %d)", cycles, MaxClockCycles)
	}
	if cycles == 0 {
		return dst, nil
	}
	bound := int(C.pz_sid_max_samples(c.p, C.uint(cycles)))
	if bound < 0 {
		return dst, errors.New("sid: sampling is not set")
	}
	if cap(dst)-len(dst) < bound {
		grown := make([]int16, len(dst), len(dst)+bound)
		copy(grown, dst)
		dst = grown
	}
	room := dst[len(dst) : len(dst)+bound]
	n := int(C.pz_sid_clock(c.p, C.uint(cycles), (*C.short)(&room[0]), C.int(bound)))
	if n < 0 {
		return dst, errors.New("sid: reSIDfp clock failed")
	}
	return dst[:len(dst)+n], nil
}

func (c *cgoChip) SetScope(on bool) error {
	if c.p == nil {
		return errClosed
	}
	var v C.int
	if on {
		v = 1
	}
	if C.pz_sid_scope_enable(c.p, v) == 0 {
		return errors.New("sid: the voice tap could not be set")
	}
	return nil
}

func (c *cgoChip) ScopeTake(dst *[3][]int16) {
	if c.p == nil {
		return
	}
	var buf [3 * 512]int16
	for {
		n := int(C.pz_sid_scope_take(c.p, (*C.short)(&buf[0]), 512))
		for i := 0; i < n; i++ {
			dst[0] = append(dst[0], buf[3*i])
			dst[1] = append(dst[1], buf[3*i+1])
			dst[2] = append(dst[2], buf[3*i+2])
		}
		if n < 512 {
			return
		}
	}
}

func (c *cgoChip) Close() {
	if c.p != nil {
		C.pz_sid_destroy(c.p)
		c.p = nil
		runtime.SetFinalizer(c, nil)
	}
}
