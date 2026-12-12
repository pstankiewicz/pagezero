package ide

import (
	"context"
	"errors"

	"pagezero/internal/debugger"
)

// Rewinder is the reverse debugging of a session (see
// docs/reverse-debugging.md). Only a VICE debug session has it; the IDE
// refuses the commands for any other.
type Rewinder interface {
	RewindEnabled() bool
	Rewind() debugger.RewindInfo
	StepBack(ctx context.Context, basic bool) error
	StepBackOver(ctx context.Context) error
	RunBack(ctx context.Context, addrs []uint16) error
	RewindTo(ctx context.Context, id uint64) error
}

var _ Rewinder = (*debugger.Session)(nil)

// ErrNoRewind: the session cannot go back (rewind is off in the settings,
// the program is in a guest language, or the machine is not debugged in
// VICE).
var ErrNoRewind = errors.New("ide: rewind is not available in this session")

// rewindTimeout bounds a rewind command; a Run Back search replays up to a
// few seconds.
const rewindTimeout = 2 * callTimeout

func (d *Debug) rewinder() Rewinder {
	r, ok := d.sess.(Rewinder)
	if !ok || !r.RewindEnabled() {
		return nil
	}
	return r
}

// CanRewind reports whether the session records a timeline to go back in.
func (d *Debug) CanRewind() bool { return d.rewinder() != nil }

// RewindInfo is the recorded timeline (empty without rewind).
func (d *Debug) RewindInfo() debugger.RewindInfo {
	if r := d.rewinder(); r != nil {
		return r.Rewind()
	}
	return debugger.RewindInfo{}
}

// doRewind runs a rewind command in the background.
func (d *Debug) doRewind(f func(ctx context.Context, r Rewinder) error) error {
	r := d.rewinder()
	if r == nil {
		return ErrNoRewind
	}
	if _, ok := d.onDrive(); ok {
		return ErrRewindDrive // the timeline is the computer's
	}
	go func() {
		defer func() {
			if p := recover(); p != nil {
				d.fail(errors.New("internal error in rewind"))
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), rewindTimeout)
		defer cancel()
		d.gate.wait(ctx) // breakpoint changes first (syncgate.go)
		if err := f(ctx, r); err != nil && !errors.Is(err, debugger.ErrNotStopped) {
			d.mu.Lock()
			d.rwErr = err
			d.mu.Unlock()
			d.notify()
		}
	}()
	return nil
}

// StepBack goes back one instruction; in a BASIC program to the start of the
// previous line.
func (d *Debug) StepBack() error {
	basic := d.basic
	return d.doRewind(func(ctx context.Context, r Rewinder) error { return r.StepBack(ctx, basic) })
}

// StepBackOver goes back over a subroutine or interrupt that just returned;
// in a BASIC program it is Step Back.
func (d *Debug) StepBackOver() error {
	if d.basic {
		return d.StepBack()
	}
	return d.doRewind(func(ctx context.Context, r Rewinder) error { return r.StepBackOver(ctx) })
}

// RunBack goes back to the newest earlier point where the program was about
// to run the line (file and line; empty file: none) or hit an enabled
// breakpoint or watchpoint.
func (d *Debug) RunBack(file string, line int) error {
	var addrs []uint16
	if file != "" && !d.basic {
		if info := d.dinfo(); info != nil {
			addrs = NewLines(info).AddrsOf(file, line)
		}
	}
	return d.doRewind(func(ctx context.Context, r Rewinder) error { return r.RunBack(ctx, addrs) })
}

// RewindTo goes to a recorded point of the timeline.
func (d *Debug) RewindTo(id uint64) error {
	return d.doRewind(func(ctx context.Context, r Rewinder) error { return r.RewindTo(ctx, id) })
}
