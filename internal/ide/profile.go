package ide

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/machine"
	"pagezero/internal/profiler"
	"pagezero/internal/settings"
)

// The profiler and the raster timeline as the UI sees them. The measuring is
// VICE's (see package profiler and docs/profiler.md); this file runs it in the
// background, keeps its outcome in [DebugStatus] and ties it to the source.
// Nothing here runs, and nothing is read from VICE, until the user asks.

// ProfileMode says what the profiler is doing.
type ProfileMode int

const (
	// ProfileIdle: not measuring.
	ProfileIdle ProfileMode = iota
	// ProfileCounting: VICE's profiler counts every cycle of the program.
	ProfileCounting
	// ProfileSampling: this VICE has no profiler; windows of its CPU history
	// are read while the program runs.
	ProfileSampling
)

// ProfileState is the state of the profiler, part of [DebugStatus].
type ProfileState struct {
	Mode ProfileMode
	// Busy is set while a start or a read of the results is under way.
	Busy bool
	// Analysis is the last result, or nil. It is never changed after it was
	// published; Gen grows with every new one (or when it is dropped).
	Analysis *profiler.Analysis
	Gen      uint64
	// Windows is the number of history windows read so far when sampling.
	Windows int
	// Err is the raw text of the last error (for a tooltip and the tools);
	// ErrKey is the id of its translated sentence (see [ErrKey]).
	Err    string
	ErrKey string
}

// TimelineState is the state of the raster timeline, part of [DebugStatus].
type TimelineState struct {
	Busy bool
	// Done and Total count the captures of the run under way.
	Done, Total int
	// Timeline is the last result, or nil; it is never changed after it was
	// published, and Gen grows with every new one.
	Timeline *profiler.Timeline
	Gen      uint64
	// Err is the raw text of the last error, ErrKey its sentence's id.
	Err    string
	ErrKey string
}

// Settings of the measurements.
const (
	// DefaultTimelineCaptures is how many reads of the CPU history one
	// timeline takes.
	DefaultTimelineCaptures = settings.DefaultTimelineCaptures
	MaxTimelineCaptures     = settings.MaxTimelineCaptures
	// sampleWindow is the instructions of one history window of the sampling
	// fallback, sampleEvery the time between two reads (the program runs in
	// between), captureGap the time between the reads of a timeline.
	sampleWindow = 4096
	sampleEvery  = 250 * time.Millisecond
	captureGap   = 60 * time.Millisecond
	// emptyRetries and emptyWait: the history is empty right after its size
	// changed and fills while the program runs.
	emptyRetries = 30
	emptyWait    = 100 * time.Millisecond
)

type profState struct {
	mode     ProfileMode
	busy     bool
	cancel   context.CancelFunc
	done     chan struct{} // closed when the sampling goroutine ended
	sampler  *profiler.Sampler
	analysis *profiler.Analysis
	gen      uint64
	windows  int
	err      string
	errKey   string
	players  []profiler.AddrRange
	tunes    []profiler.Tune
}

type timelineState struct {
	busy        bool
	cancel      context.CancelFunc
	done, total int
	tl          *profiler.Timeline
	gen         uint64
	err         string
	errKey      string
	captures    int
	thenVIC     bool // a Capture frame is under way: the VIC capture follows
}

func (d *Debug) profileStateLocked() ProfileState {
	p := &d.prof
	return ProfileState{Mode: p.mode, Busy: p.busy, Analysis: p.analysis, Gen: p.gen, Windows: p.windows, Err: p.err, ErrKey: p.errKey}
}

func (d *Debug) timelineStateLocked() TimelineState {
	t := &d.tline
	return TimelineState{Busy: t.busy, Done: t.done, Total: t.total, Timeline: t.tl, Gen: t.gen, Err: t.err, ErrKey: t.errKey}
}

// SetPlayerRanges tells the profiler which addresses hold the music player
// (the music segments of the memory map); routines there are marked as the
// player whatever they are called.
func (d *Debug) SetPlayerRanges(r []profiler.AddrRange) {
	d.mu.Lock()
	d.prof.players = append([]profiler.AddrRange(nil), r...)
	d.mu.Unlock()
}

// SetTunes tells the profiler which music tunes the project has: time in a
// tune's memory is attributed to the tune, in the profile and in the raster
// timeline.
func (d *Debug) SetTunes(t []profiler.Tune) {
	d.mu.Lock()
	d.prof.tunes = append([]profiler.Tune(nil), t...)
	d.mu.Unlock()
}

// SetTimelineCaptures sets how many reads of the CPU history one timeline
// takes (the setting debug.timeline_captures); 0 means the default.
func (d *Debug) SetTimelineCaptures(n int) {
	d.mu.Lock()
	d.tline.captures = n
	d.mu.Unlock()
}

func clampCaptures(n int) int {
	if n <= 0 {
		return DefaultTimelineCaptures
	}
	return min(n, MaxTimelineCaptures)
}

func (d *Debug) source() profiler.Source {
	d.mu.Lock()
	players, tunes := d.prof.players, d.prof.tunes
	d.mu.Unlock()
	return profiler.NewInfoSource(d.dinfo(), players).WithTunes(tunes)
}

// profileErr is the key and the raw text of a profiler or timeline error.
func profileErr(err error) (key, raw string) { return toolErr(err, "toolerr_no_profiler") }

// setProfErrLocked records the profiler's error; nil clears it.
func (d *Debug) setProfErrLocked(err error) {
	d.prof.errKey, d.prof.err = profileErr(err)
}

// autoProfile starts VICE's profiler when the session starts, so that the
// counts (and the heat map's exact executes) cover the whole run: it costs the
// emulation nothing measurable. A VICE without a profiler is left alone, with
// no message and no sampling; the Profiler tab starts that when asked.
func (d *Debug) autoProfile() {
	d.mu.Lock()
	if d.closed || d.prof.busy || d.prof.mode != ProfileIdle {
		d.mu.Unlock()
		return
	}
	d.prof.busy = true
	d.wg.Add(1)
	d.mu.Unlock()
	go func() {
		defer d.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		err := d.sess.ProfileStart(ctx)
		cancel()
		d.mu.Lock()
		d.prof.busy = false
		if err == nil && d.prof.mode == ProfileIdle {
			d.prof.mode = ProfileCounting
		}
		d.mu.Unlock()
		d.notify()
	}()
}

// restartProfiler clears the counts of the profiler run when it is counting
// (VICE's "prof on" starts it again). The Profiler tab's restart and the heat
// map's reset both come here: there is one run per session.
func (d *Debug) restartProfiler() {
	_ = d.tryRestartProfiler()
}

// tryRestartProfiler is restartProfiler that says why it did not restart: a
// coverage run counts with the same profiler run, so it is left alone and
// ErrCoverageRunning is returned (audit 48, A48-P3).
func (d *Debug) tryRestartProfiler() error {
	d.mu.Lock()
	counting := d.prof.mode == ProfileCounting && !d.closed
	coverage := d.cov.mode == CoverageRunning || d.cov.busy
	d.mu.Unlock()
	if !counting {
		return nil
	}
	if coverage {
		return ErrCoverageRunning
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	return d.sess.ProfileStart(ctx)
}

// refuseForCoverageLocked reports, as the profiler's error, that a restart or
// a stop would ruin the coverage run under way, and returns true then.
func (d *Debug) refuseForCoverageLocked() bool {
	if d.cov.mode != CoverageRunning && !d.cov.busy {
		return false
	}
	d.setProfErrLocked(ErrCoverageRunning)
	return true
}

// ProfileStart starts the profiler: VICE's own when it has one (every cycle
// is counted from now on), else sampling of the CPU history. The program
// keeps running. The session's profiler run starts with the session; while it
// is counting, this restarts it, which clears the counts of the Profiler tab
// and of the heat map's exact layer alike. It does nothing while sampling.
func (d *Debug) ProfileStart() {
	d.mu.Lock()
	if d.closed || d.prof.busy || d.prof.mode == ProfileSampling {
		d.mu.Unlock()
		return
	}
	if d.refuseForCoverageLocked() {
		d.mu.Unlock()
		d.notify()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.prof.busy, d.prof.cancel = true, cancel
	d.setProfErrLocked(nil)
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
			cctx, ccancel := context.WithTimeout(ctx, callTimeout)
			err = d.sess.ProfileStart(cctx)
			ccancel()
		}()
		if errors.Is(err, debugger.ErrUnsupported) {
			d.startSampling(ctx, cancel)
			return
		}
		d.mu.Lock()
		d.prof.busy = false
		if err != nil {
			d.setProfErrLocked(err)
			d.prof.cancel = nil
		} else {
			d.prof.mode = ProfileCounting
			d.heat.mu.Lock()
			d.heat.exactOK = false // the counts begin again: collect them afresh
			d.heat.mu.Unlock()
		}
		d.mu.Unlock()
		d.notify()
	}()
}

// startSampling is the fallback for a VICE without a profiler: it reads
// windows of the CPU history at a bounded rate until ctx ends.
func (d *Debug) startSampling(ctx context.Context, cancel context.CancelFunc) {
	d.mu.Lock()
	d.prof.mode, d.prof.busy = ProfileSampling, false
	d.prof.sampler = profiler.NewSampler()
	d.prof.windows = 0
	done := make(chan struct{})
	d.prof.done = done
	smp := d.prof.sampler
	d.mu.Unlock()
	d.notify()
	defer close(done)
	// fail ends the sampling for good: the profiler goes back to Idle, so
	// that Start works again, and the windows read so far are kept as the
	// result, as Stop does (audit 48, A48-P4).
	fail := func(err error) {
		cancel()
		var p *profiler.Profile
		d.mu.Lock()
		if smp.Windows() > 0 {
			p = smp.Profile()
		}
		d.mu.Unlock()
		var a *profiler.Analysis
		if p != nil {
			a = profiler.Analyze(p, d.source())
		}
		d.mu.Lock()
		d.setProfErrLocked(err)
		if d.prof.sampler == smp {
			d.prof.mode, d.prof.cancel, d.prof.done, d.prof.sampler = ProfileIdle, nil, nil, nil
			if a != nil {
				d.prof.analysis = a
				d.prof.gen++
			}
		}
		d.mu.Unlock()
		d.notify()
	}
	pctx, pcancel := context.WithTimeout(ctx, callTimeout)
	_, err := d.sess.PrepareHistory(pctx, debugger.MinHistory)
	pcancel()
	if err != nil {
		fail(err)
		return
	}
	t := time.NewTimer(sampleEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cctx, ccancel := context.WithTimeout(ctx, callTimeout)
		hc, err := d.sess.CaptureHistory(cctx, sampleWindow)
		ccancel()
		switch {
		case err == nil:
			d.mu.Lock()
			smp.Add(hc.Entries)
			d.prof.windows = smp.Windows()
			d.mu.Unlock()
			d.notify()
		case ctx.Err() != nil:
			return
		case errors.Is(err, debugger.ErrHistoryEmpty):
		default:
			fail(err)
			return
		}
		t.Reset(sampleEvery)
	}
}

// ProfileStop ends the profiler and shows what it found: the heat map and
// the hottest routines. Without a running profiler it does nothing.
func (d *Debug) ProfileStop() { d.profileRead(true) }

// ProfileSnapshot shows what the profiler found so far and lets it go on.
// It works with VICE's profiler only (sampling just keeps sampling).
func (d *Debug) ProfileSnapshot() { d.profileRead(false) }

func (d *Debug) profileRead(stop bool) {
	d.mu.Lock()
	if d.closed || d.prof.busy || d.prof.mode == ProfileIdle {
		d.mu.Unlock()
		return
	}
	if stop && d.prof.mode == ProfileCounting && d.refuseForCoverageLocked() {
		d.mu.Unlock()
		d.notify()
		return
	}
	mode := d.prof.mode
	d.prof.busy = true
	d.setProfErrLocked(nil)
	cancel, done, smp := d.prof.cancel, d.prof.done, d.prof.sampler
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
			switch {
			case mode == ProfileSampling && stop:
				if cancel != nil {
					cancel()
				}
				if done != nil {
					<-done
				}
				d.mu.Lock()
				p = smp.Profile()
				d.mu.Unlock()
			case mode == ProfileSampling:
				d.mu.Lock()
				p = smp.Profile()
				d.mu.Unlock()
			default:
				ctx, c := context.WithTimeout(context.Background(), 4*callTimeout)
				defer c()
				p, err = d.sess.ProfileCollect(ctx, stop)
			}
		}()
		var a *profiler.Analysis
		if err == nil && p != nil {
			a = profiler.Analyze(p, d.source())
		}
		d.mu.Lock()
		d.prof.busy = false
		if err != nil {
			d.setProfErrLocked(err)
		}
		if a != nil {
			d.prof.analysis = a
			d.prof.gen++
		}
		if stop && (err == nil || mode == ProfileCounting) {
			d.prof.mode, d.prof.cancel, d.prof.done, d.prof.sampler = ProfileIdle, nil, nil, nil
		}
		d.mu.Unlock()
		d.notify()
	}()
}

// ProfileClear drops the last result: the heat map goes away.
func (d *Debug) ProfileClear() {
	d.mu.Lock()
	if d.prof.analysis != nil {
		d.prof.analysis = nil
		d.prof.gen++
	}
	d.mu.Unlock()
	d.notify()
}

// cancelProfiling ends the background work of the profiler and the timeline;
// the session is closing.
func (d *Debug) cancelProfiling() {
	d.mu.Lock()
	pc, tc := d.prof.cancel, d.tline.cancel
	d.mu.Unlock()
	if pc != nil {
		pc()
	}
	if tc != nil {
		tc()
	}
}

// TimelineCapture records the raster timeline: it reads the CPU history of
// the running program a few times (the program is stopped for a moment for
// each read) and places every instruction on its raster line. It does nothing
// while one is under way.
func (d *Debug) TimelineCapture() { d.timelineCapture(false) }

// CaptureFrame records the raster timeline and then the VIC-II register
// writes of a frame: the two captures share the program's stops, so they run
// one after the other. On a machine without a VIC-II only the timeline is
// recorded. It does nothing while a timeline capture is under way.
func (d *Debug) CaptureFrame() { d.timelineCapture(true) }

func (d *Debug) timelineCapture(thenVIC bool) {
	d.mu.Lock()
	if d.closed || d.tline.busy {
		d.mu.Unlock()
		return
	}
	d.tline.thenVIC = thenVIC && HasVICII(d.mach)
	total := clampCaptures(d.tline.captures)
	ctx, cancel := context.WithCancel(context.Background())
	d.tline.busy, d.tline.cancel, d.tline.err, d.tline.errKey, d.tline.done, d.tline.total = true, cancel, "", "", 0, total
	timing := d.timing
	d.wg.Add(1)
	d.mu.Unlock()
	d.notify()
	go func() {
		defer d.wg.Done()
		defer cancel()
		var tl *profiler.Timeline
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("internal error: %v", r)
				}
			}()
			tl, err = d.captureTimeline(ctx, timing, total)
		}()
		d.mu.Lock()
		d.tline.busy, d.tline.cancel = false, nil
		if tl != nil && len(tl.Frames) > 0 {
			d.tline.tl = tl
			d.tline.gen++
		}
		if err != nil && ctx.Err() == nil {
			d.tline.errKey, d.tline.err = toolErr(err, "")
		}
		next := d.tline.thenVIC && err == nil && ctx.Err() == nil
		d.tline.thenVIC = false
		d.mu.Unlock()
		d.notify()
		if next {
			_ = d.CaptureVICFrame()
		}
	}()
}

func (d *Debug) captureTimeline(ctx context.Context, timing machine.Timing, total int) (*profiler.Timeline, error) {
	src := d.source()
	tl := profiler.NewTimeline(timing)
	pctx, pcancel := context.WithTimeout(ctx, callTimeout)
	_, err := d.sess.PrepareHistory(pctx, debugger.MinHistory)
	pcancel()
	if err != nil {
		return nil, err
	}
	for i := 0; i < total; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return tl, nil
			case <-time.After(captureGap):
			}
		}
		var hc debugger.HistoryCapture
		for try := 0; ; try++ {
			cctx, ccancel := context.WithTimeout(ctx, callTimeout)
			hc, err = d.sess.CaptureHistory(cctx, debugger.MinHistory)
			ccancel()
			if !errors.Is(err, debugger.ErrHistoryEmpty) || try >= emptyRetries {
				break
			}
			select {
			case <-ctx.Done():
				return tl, nil
			case <-time.After(emptyWait):
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return tl, nil
			}
			return tl, err
		}
		if _, err := tl.Add(hc.Entries, hc.Stop, src); err != nil {
			return tl, err
		}
		d.mu.Lock()
		d.tline.done = i + 1
		d.mu.Unlock()
		d.notify()
	}
	return tl, nil
}

// CancelTimeline ends a capture under way; what was captured so far is kept.
func (d *Debug) CancelTimeline() bool {
	d.mu.Lock()
	cancel := d.tline.cancel
	d.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}
