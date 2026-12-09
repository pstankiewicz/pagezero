package debugger

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/vice/binmon"
	"pagezero/internal/vicline"
)

// CaptureVICFrame records one frame of VIC-II register writes (see package
// vicline). The program is paused, a stopping store watchpoint is put on
// $D000-$D3FF and the program is run for one frame; each write is a stop and
// a resume of the emulation, so the cost grows with the number of writes
// (opt.MaxEvents bounds it). The user's breakpoints and watchpoints are
// switched off meanwhile; when it returns they are on again, the temporary
// watchpoint is gone and the program runs on if it was running.
func (s *Session) CaptureVICFrame(ctx context.Context, opt vicline.Options) (*vicline.Capture, error) {
	if !s.measuring.CompareAndSwap(false, true) {
		return nil, ErrMeasuring
	}
	defer s.measuring.Store(false)
	return vicline.Run(ctx, &vicDriver{s: s}, opt)
}

// vicDriver is the session as a [vicline.Driver].
type vicDriver struct {
	s          *Session
	wasRunning bool
	disabled   []int
	wp         int
	hasWP      bool
}

func (d *vicDriver) Begin(ctx context.Context) error {
	s := d.s
	d.wasRunning = s.State() == Running
	if err := s.Pause(ctx); err != nil {
		return err
	}
	if st := s.LastStop(); st == nil || !st.Registers.HasRaster {
		d.End()
		return ErrUnsupported
	}
	if err := d.setup(ctx); err != nil {
		d.End() // Run calls End only after a Begin that worked
		return err
	}
	return nil
}

func (d *vicDriver) setup(ctx context.Context) error {
	s := d.s
	for _, p := range s.Points() {
		if p.Enabled {
			if err := s.SetPointEnabled(ctx, p.ID, false); err != nil {
				return err
			}
			d.disabled = append(d.disabled, p.ID)
		}
	}
	p, err := s.AddWatchpoint(ctx, WatchSpec{Addr: 0xD000, Len: 0x400, Mode: binmon.OpStore})
	if err != nil {
		return err
	}
	d.wp, d.hasWP = p.ID, true
	return nil
}

func (d *vicDriver) End() {
	s := d.s
	bg, cancel := context.WithTimeout(context.Background(), 4*s.opt.CallTimeout)
	defer cancel()
	if s.State() == Running {
		_ = s.Pause(bg)
	}
	if d.hasWP {
		_ = s.RemovePoint(bg, d.wp)
		d.hasWP = false
	}
	for _, id := range d.disabled {
		_ = s.SetPointEnabled(bg, id, true)
	}
	d.disabled = nil
	if d.wasRunning && s.State() == Stopped {
		_ = s.Continue(bg)
	}
	d.wasRunning = false
}

// maxFrameStartStops is how many writes a run to the start of the frame may
// meet on the way before it gives up.
const maxFrameStartStops = 64

func (d *vicDriver) FrameStart(ctx context.Context) error {
	for i := 0; i < maxFrameStartStops; i++ {
		st, err := d.s.measureStep(ctx, func(c context.Context) error { return d.s.RunToRaster(c, 0) })
		if err != nil {
			return err
		}
		switch st.Reason {
		case ReasonRaster:
			return nil
		case ReasonWatchpoint:
		default:
			return fmt.Errorf("debugger: the capture was interrupted by a stop (%v) at %s", st.Reason, hex4(st.PC))
		}
	}
	return errors.New("debugger: the program does not reach the start of a frame")
}

func (d *vicDriver) Read(ctx context.Context, addr uint16, n int) ([]byte, error) {
	v, err := d.s.ReadMemory(ctx, "", addr, n)
	return v.Data, err
}

func (d *vicDriver) Next(ctx context.Context) (vicline.Hit, error) {
	st, err := d.s.measureStep(ctx, func(c context.Context) error { return d.s.RunToRaster(c, 0) })
	if err != nil {
		return vicline.Hit{}, err
	}
	h := vicline.Hit{
		Line: int(st.Registers.Raster), Cycle: int(st.Registers.Cycle), PC: st.PC,
		A: st.Registers.A, X: st.Registers.X, Y: st.Registers.Y, Port1: st.Registers.Port1,
	}
	switch st.Reason {
	case ReasonRaster:
		h.Kind = vicline.HitFrame
	case ReasonWatchpoint:
		h.Kind = vicline.HitWrite
		if a := st.Access; a != nil && a.Write {
			h.PC, h.Addr, h.HasAccess = a.PC, a.Addr, true
		}
	default:
		return h, fmt.Errorf("debugger: the capture was interrupted by a stop (%v) at %s", st.Reason, hex4(st.PC))
	}
	return h, nil
}
