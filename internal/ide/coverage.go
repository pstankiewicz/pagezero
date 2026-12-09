package ide

import (
	"context"
	"errors"
	"fmt"

	"pagezero/internal/debugger"
	"pagezero/internal/profiler"
)

// Code coverage of a debug session: which instructions of the program ran.
// The data is VICE's own profiler (the session's one profiler run, see
// profile.go), which counts every executed instruction exactly, so nothing is
// missed that ran between the start and the stop. Starting restarts that run
// (the Profiler tab's counts and the heat map's exact layer start again with
// it); stopping reads every function that ran. The source lines come from the
// debug information (package coverage, in the UI). A VICE without a profiler
// (before 3.8) has no coverage: sampling could not tell "never ran" from
// "was not sampled".

// CoverageMode says what the coverage run is doing.
type CoverageMode int

const (
	// CoverageOff: no run is under way.
	CoverageOff CoverageMode = iota
	// CoverageRunning: the program runs and VICE counts.
	CoverageRunning
)

// CoverageState is the state of code coverage, part of [DebugStatus].
type CoverageState struct {
	Mode CoverageMode
	// Busy is set while a start or a read is under way.
	Busy bool
	// Instrs are the addresses of the instructions that ran (every Count is
	// above 0), in address order; nil before the first stop. It is never
	// changed after it was published; Gen grows with every new result and
	// when it is dropped.
	Instrs []profiler.InstrStat
	Gen    uint64
	// Truncated is set when the emulator ran more functions than are read.
	Truncated bool
	Err       string
}

type covState struct {
	mode      CoverageMode
	busy      bool
	instrs    []profiler.InstrStat
	gen       uint64
	truncated bool
	err       string
}

func (d *Debug) coverageStateLocked() CoverageState {
	c := &d.cov
	return CoverageState{Mode: c.mode, Busy: c.busy, Instrs: c.instrs, Gen: c.gen, Truncated: c.truncated, Err: c.err}
}

// CoverageStart starts a coverage run: VICE's profiler is restarted, so that
// what ran before is not counted. The program keeps running.
func (d *Debug) CoverageStart() {
	d.mu.Lock()
	if d.closed || d.cov.busy || d.prof.busy {
		d.mu.Unlock()
		return
	}
	if d.prof.mode == ProfileSampling {
		d.cov.err = "this VICE has no profiler (VICE 3.8 or later is needed)"
		d.mu.Unlock()
		d.notify()
		return
	}
	d.cov.busy, d.cov.err = true, ""
	d.wg.Add(1)
	d.mu.Unlock()
	d.notify()
	go func() {
		defer d.wg.Done()
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("internal error: %v", r)
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
			defer cancel()
			err = d.sess.ProfileStart(ctx)
		}()
		d.mu.Lock()
		d.cov.busy = false
		if err != nil {
			d.cov.err = coverageMessage(err)
		} else {
			d.cov.mode = CoverageRunning
			if d.cov.instrs != nil {
				d.cov.instrs = nil
				d.cov.gen++
			}
			if d.prof.mode == ProfileIdle {
				d.prof.mode = ProfileCounting
			}
			d.heat.mu.Lock()
			d.heat.exactOK = false
			d.heat.mu.Unlock()
		}
		d.mu.Unlock()
		d.notify()
	}()
}

// CoverageStop ends the run and reads which instructions ran. The profiler
// itself goes on (the Profiler tab and the heat map use it).
func (d *Debug) CoverageStop() {
	d.mu.Lock()
	if d.closed || d.cov.busy || d.cov.mode != CoverageRunning {
		d.mu.Unlock()
		return
	}
	d.cov.busy, d.cov.err = true, ""
	d.wg.Add(1)
	d.mu.Unlock()
	d.notify()
	go func() {
		defer d.wg.Done()
		var p *profiler.Profile
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("internal error: %v", r)
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 16*callTimeout)
			defer cancel()
			p, err = d.sess.CoverageCollect(ctx)
		}()
		d.mu.Lock()
		d.cov.busy = false
		if err != nil {
			d.cov.err = coverageMessage(err)
		} else if p != nil {
			d.cov.instrs = executed(p)
			d.cov.truncated = p.Truncated
			d.cov.mode = CoverageOff
			d.cov.gen++
		}
		d.mu.Unlock()
		d.notify()
	}()
}

// CoverageClear drops the last result and ends a run under way (the
// profiler is left alone).
func (d *Debug) CoverageClear() {
	d.mu.Lock()
	if d.cov.busy {
		d.mu.Unlock()
		return
	}
	d.cov.mode, d.cov.err, d.cov.truncated = CoverageOff, "", false
	if d.cov.instrs != nil {
		d.cov.instrs = nil
		d.cov.gen++
	}
	d.mu.Unlock()
	d.notify()
}

// executed keeps the instructions that ran at least once.
func executed(p *profiler.Profile) []profiler.InstrStat {
	out := make([]profiler.InstrStat, 0, len(p.Instrs))
	for _, in := range p.Instrs {
		if in.Count > 0 {
			out = append(out, in)
		}
	}
	return out
}

func coverageMessage(err error) string {
	if errors.Is(err, debugger.ErrUnsupported) {
		return "this VICE has no profiler (VICE 3.8 or later is needed)"
	}
	return profileMessage(err)
}
