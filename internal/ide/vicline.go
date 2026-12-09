package ide

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/debugger"
	"pagezero/internal/machine"
	"pagezero/internal/vicline"
)

// The VIC-II frame view: one frame of register writes, each with the code
// that made it. The capture is package vicline's (a stopping store
// watchpoint on $D000-$D3FF while the program runs for one frame); this file
// runs it in the background, ties the writes to the source and keeps the
// result in [DebugStatus]. Nothing runs until the user asks.

// VICState is the state of the VIC-II frame view, part of [DebugStatus].
type VICState struct {
	// Busy is set while a capture is under way.
	Busy bool
	// Capture is the last result, or nil. It is never changed after it was
	// published; Gen grows with every new one (or when it is dropped).
	Capture *vicline.Capture
	Gen     uint64
	Err     string
}

type vicDebugState struct {
	busy    bool
	cancel  context.CancelFunc
	capture *vicline.Capture
	gen     uint64
	err     string
}

func (d *Debug) vicStateLocked() VICState {
	v := &d.vic
	return VICState{Busy: v.busy, Capture: v.capture, Gen: v.gen, Err: v.err}
}

// HasVICII reports whether the machine's emulator has a VIC-II (the C64 and
// the C128): the others have another video chip (the VIC-20's VIC, the
// Plus/4's TED, the X16's VERA, the MEGA65's VIC-IV).
func HasVICII(m machine.Profile) bool {
	return m.IsVICE() && (m.ID == machine.C64.ID || m.ID == machine.C128.ID)
}

// ErrNoVICII is what CaptureVICFrame returns on a machine without a VIC-II.
var ErrNoVICII = vicline.ErrNoVIC

// CaptureVICFrame records one frame of VIC-II register writes in the
// background. The program is paused while it is set up and for each write;
// when it ends the program runs on if it was running. It does nothing while
// a capture is under way, and refuses on a machine without a VIC-II.
func (d *Debug) CaptureVICFrame() error {
	d.mu.Lock()
	if d.closed || d.vic.busy {
		d.mu.Unlock()
		return nil
	}
	if !HasVICII(d.mach) {
		d.mu.Unlock()
		return ErrNoVICII
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.vic.busy, d.vic.cancel, d.vic.err = true, cancel, ""
	tm := vicline.Timing{Lines: d.timing.Lines, CyclesPerLine: d.timing.CyclesPerLine}
	d.wg.Add(1)
	d.mu.Unlock()
	d.notify()
	go func() {
		defer d.wg.Done()
		defer cancel()
		var c *vicline.Capture
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("internal error: %v", r)
				}
			}()
			c, err = d.sess.CaptureVICFrame(ctx, vicline.Options{Timing: tm})
			if c != nil {
				d.annotateVIC(c)
			}
		}()
		d.mu.Lock()
		d.vic.busy, d.vic.cancel = false, nil
		if c != nil && err == nil && ctx.Err() == nil {
			d.vic.capture = c
			d.vic.gen++
		}
		if err != nil && ctx.Err() == nil {
			d.vic.err = vicMessage(err)
		}
		d.mu.Unlock()
		d.notify()
	}()
	return nil
}

// annotateVIC finds the source line and the routine of every write.
func (d *Debug) annotateVIC(c *vicline.Capture) {
	src := d.source()
	for i := range c.Writes {
		w := &c.Writes[i]
		if f, l, ok := src.LineAt(w.PC); ok {
			w.File, w.SrcLine, w.HasSrc = f, l, true
		}
		if r, ok := src.RoutineAt(w.PC); ok {
			w.Label = r.Name
		}
	}
}

// CancelVIC ends a capture under way; nothing of it is kept.
func (d *Debug) CancelVIC() bool {
	d.mu.Lock()
	cancel := d.vic.cancel
	d.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

// ClearVIC drops the last result.
func (d *Debug) ClearVIC() {
	d.mu.Lock()
	if d.vic.capture != nil {
		d.vic.capture = nil
		d.vic.gen++
	}
	d.mu.Unlock()
	d.notify()
}

func vicMessage(err error) string {
	if errors.Is(err, debugger.ErrUnsupported) {
		return "this machine does not report the raster line"
	}
	return profileMessage(err)
}
