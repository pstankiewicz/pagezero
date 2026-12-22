package ide

import (
	"context"
	"errors"
	"sync"
	"time"

	"pagezero/internal/c64/memgfx"
	"pagezero/internal/debugger"
	"pagezero/internal/heat"
)

// heatSample is how many instructions of history one sample reads.
const heatSample = 8192

// heatState is the memory heat map of a debug session.
type heatState struct {
	mu   sync.Mutex
	m    heat.Map
	gen  uint64 // the stop last sampled
	done bool

	// The exact layer reads the session's one profiler run (see profile.go);
	// exactGen is the stop last collected at.
	exactGen uint64
	exactOK  bool
	// The changes layer: RAM as last seen, for the diff; the stop last diffed
	// at; and the poller that diffs while the program runs.
	prev      []byte
	changeGen uint64
	changeOK  bool
	watching  uint64 // the token of the running poller, 0 for none
	watchStop context.CancelFunc
	nextWatch uint64
	lastDone  chan struct{} // closed when the latest poller has returned (tests wait on it)
	diffMu    sync.Mutex

	// The exact write layer: watchpoints on a chosen range (writecount.go).
	wr writeCountState
}

// changeEvery is how often RAM is read while the program runs for the changes
// layer: a 64 KB read halts the emulator for the time of the read, four times
// a second.
var changeEvery = 250 * time.Millisecond

// GfxRequest says what the memory graphics tab draws.
type GfxRequest struct {
	Opts memgfx.Options
	Addr uint16
	// ScreenAt, when set, reads the 1000-byte screen matrix at ScreenAddr and
	// the colour RAM for bitmap colours.
	ScreenAt   bool
	ScreenAddr uint16
}

// HeatRequest says what the heat map tab shows.
type HeatRequest struct {
	Mode heat.Mode
	// Fade dims the old counts at every sample.
	Fade bool
	// Reset clears the counts before the sample.
	Reset bool
}

// HeatAt returns the counts of an address.
func (d *Debug) HeatAt(addr uint16) heat.Counts {
	d.heat.mu.Lock()
	defer d.heat.mu.Unlock()
	return d.heat.m.At(addr)
}

// HeatReset clears the heat map; the next stop starts counting again. The
// exact layer restarts the profiler at the next stop it is shown.
func (d *Debug) HeatReset() {
	d.heat.mu.Lock()
	d.heat.m.Reset()
	d.heat.prev, d.heat.exactOK, d.heat.changeOK = nil, false, false
	d.heat.mu.Unlock()
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.restartProfiler()
		d.resetWrites()
	}()
	d.bump()
}

// readRAM reads the 64 KB of RAM under ROM and I/O (no side effects).
func (d *Debug) readRAM(ctx context.Context) ([]byte, error) {
	mem := make([]byte, 0, 0x10000)
	for _, base := range []uint16{0, 0x8000} {
		mv, err := d.sess.ReadMemory(ctx, debugger.BankRAM, base, 0x8000)
		if err != nil {
			return nil, err
		}
		mem = append(mem, mv.Data...)
	}
	return mem, nil
}

// diffRAM reads RAM and counts the bytes that changed since the last read.
// The first read is the baseline.
func (d *Debug) diffRAM(ctx context.Context) error {
	h := &d.heat
	h.diffMu.Lock()
	defer h.diffMu.Unlock()
	cur, err := d.readRAM(ctx)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if ctx.Err() != nil {
		// Cancelled while the read was in flight (the poller was stopped):
		// the result is stale, apply nothing.
		return ctx.Err()
	}
	if h.prev != nil {
		h.m.AddChanges(h.prev, cur)
	}
	h.prev = cur
	return nil
}

// WatchChanges starts or stops the poller of the changes layer: while the
// program runs, RAM is read every changeEvery and the bytes that changed are
// counted. The poller ends by itself when the program stops or a read fails;
// call it again when the program runs on. It is not started for a layer that
// is not shown, so nothing polls while the heat map is not looking.
func (d *Debug) WatchChanges(on bool) {
	h := &d.heat
	h.mu.Lock()
	defer h.mu.Unlock()
	if !on {
		// Stop never waits: it runs on the UI goroutine, and a read in flight
		// may sit behind a slow monitor command. Instead the poller applies
		// nothing once stopped (diffRAM checks under h.mu, which this holds),
		// and reads no more. Close waits for the goroutine through d.wg.
		if h.watchStop != nil {
			h.watchStop()
			h.watchStop, h.watching = nil, 0
		}
		return
	}
	if h.watching != 0 || d.sess.State() != debugger.Running {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.nextWatch++
	token := h.nextWatch
	h.watching, h.watchStop = token, cancel
	done := make(chan struct{})
	h.lastDone = done
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer close(done)
		defer func() {
			h.mu.Lock()
			if h.watching == token {
				h.watching, h.watchStop = 0, nil
			}
			h.mu.Unlock()
		}()
		t := time.NewTicker(changeEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			if ctx.Err() != nil || d.sess.State() != debugger.Running {
				return
			}
			rctx, c := context.WithTimeout(ctx, callTimeout)
			err := d.diffRAM(rctx)
			c()
			if err != nil {
				return
			}
		}
	}()
}

// ErrNoExactHeat says the emulator has no profiler to count executions with.
var ErrNoExactHeat = errors.New("the emulator has no profiler: no exact execution counts")

// collectExact takes the exact execution counts of every instruction since
// the session's profiler run started (at the start of the session, or at its
// last restart). When the profiler was stopped, it is started again here.
func (d *Debug) collectExact(ctx context.Context) error {
	h := &d.heat
	d.mu.Lock()
	mode := d.prof.mode
	d.mu.Unlock()
	switch mode {
	case ProfileSampling:
		return ErrNoExactHeat // the profiler tab is sampling: this VICE has no profiler
	case ProfileIdle:
		if err := d.sess.ProfileStart(ctx); err != nil {
			if errors.Is(err, debugger.ErrUnsupported) || errors.Is(err, debugger.ErrNoTextMonitor) {
				return ErrNoExactHeat
			}
			return err
		}
		d.mu.Lock()
		if d.prof.mode == ProfileIdle {
			d.prof.mode = ProfileCounting
		}
		d.mu.Unlock()
		d.notify()
	}
	p, err := d.sess.ProfileCollect(ctx, false)
	if err != nil || p == nil {
		if err == nil {
			err = ErrNoExactHeat
		}
		return err
	}
	addrs, counts := make([]uint16, 0, len(p.Instrs)), make([]uint64, 0, len(p.Instrs))
	for _, in := range p.Instrs {
		addrs, counts = append(addrs, in.Addr), append(counts, in.Count)
	}
	h.mu.Lock()
	h.m.SetExact(addrs, counts)
	h.mu.Unlock()
	return nil
}

// ErrHeatEmpty says the emulator's history is still empty: let the program
// run for a moment and sample again.
var ErrHeatEmpty = errors.New("the CPU history is still empty")

// SampleHeat reads the CPU history and the memory of the stopped program and
// counts the instructions that are new. It returns how many it counted.
func (d *Debug) SampleHeat(ctx context.Context, fade bool) (int, error) {
	hc, err := d.sess.CaptureHistory(ctx, heatSample)
	if err != nil {
		if errors.Is(err, debugger.ErrHistoryEmpty) {
			return 0, ErrHeatEmpty
		}
		return 0, err
	}
	if len(hc.CPU) != len(hc.Entries) {
		return 0, errors.New("the history has no registers")
	}
	mem := make([]byte, 0, 0x10000)
	for _, base := range []uint16{0, 0x8000} {
		mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, base, 0x8000)
		if err != nil {
			return 0, err
		}
		mem = append(mem, mv.Data...)
	}
	items := make([]heat.Item, len(hc.Entries))
	for i, e := range hc.Entries {
		c := hc.CPU[i]
		items[i] = heat.Item{PC: e.PC, Clock: e.Clock, A: c.A, X: c.X, Y: c.Y, SP: c.SP, P: c.P}
	}
	d.heat.mu.Lock()
	defer d.heat.mu.Unlock()
	if fade {
		d.heat.m.Fade(3, 4)
	}
	return d.heat.m.Ingest(items, mem), nil
}

// fetchHeat samples once per stop and draws the map.
func (d *Debug) fetchHeat(ctx context.Context, snap *Snapshot, req HeatRequest) {
	if req.Reset {
		d.heat.mu.Lock()
		d.heat.m.Reset()
		d.heat.done = false
		d.heat.prev, d.heat.exactOK, d.heat.changeOK = nil, false, false
		d.heat.mu.Unlock()
		if err := d.tryRestartProfiler(); errors.Is(err, ErrCoverageRunning) {
			// The exact layer keeps counting from the coverage run's start;
			// say so instead of showing it as reset (audit 48, A48-P3).
			snap.fail(WantHeat, err)
		}
		d.resetWrites()
	}
	d.heat.mu.Lock()
	need := !d.heat.done || d.heat.gen != snap.Gen
	needExact := req.Mode == heat.ModeExactExecs && (!d.heat.exactOK || d.heat.exactGen != snap.Gen)
	needChanges := req.Mode == heat.ModeChanges && (!d.heat.changeOK || d.heat.changeGen != snap.Gen)
	d.heat.mu.Unlock()
	if needExact {
		if err := d.collectExact(ctx); err != nil {
			snap.fail(WantHeat, err)
		} else {
			d.heat.mu.Lock()
			d.heat.exactGen, d.heat.exactOK = snap.Gen, true
			d.heat.mu.Unlock()
		}
	}
	if needChanges {
		if err := d.diffRAM(ctx); err != nil {
			snap.fail(WantHeat, err)
		} else {
			d.heat.mu.Lock()
			d.heat.changeGen, d.heat.changeOK = snap.Gen, true
			d.heat.mu.Unlock()
		}
	}
	if req.Mode == heat.ModeExactWrites {
		d.fetchExactWrites(ctx, snap)
	}
	if need {
		if _, err := d.SampleHeat(ctx, req.Fade); err != nil {
			snap.fail(WantHeat, err)
		} else {
			d.heat.mu.Lock()
			d.heat.gen, d.heat.done = snap.Gen, true
			d.heat.mu.Unlock()
		}
	}
	d.heat.mu.Lock()
	snap.Heat = d.heat.m.Image(req.Mode)
	switch req.Mode {
	case heat.ModeExactExecs:
		snap.HeatTotal = d.heat.m.ExactTotal()
	case heat.ModeChanges:
		snap.HeatTotal = d.heat.m.ChangedTotal()
	case heat.ModeExactWrites:
		snap.HeatTotal = d.heat.m.ExactWritesTotal()
	default:
		snap.HeatTotal = d.heat.m.Total()
	}
	d.heat.mu.Unlock()
}

// fetchGfx reads the bytes at the address and draws them.
func (d *Debug) fetchGfx(ctx context.Context, snap *Snapshot, req GfxRequest) {
	o := req.Opts
	n := min(memgfx.Need(o), 0x10000-int(req.Addr))
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, req.Addr, n)
	if err != nil {
		snap.fail(WantMemGfx, err)
		return
	}
	if req.ScreenAt && (o.Mode == memgfx.Bitmap || o.Mode == memgfx.BitmapMulti) {
		if sm, err := d.sess.ReadMemory(ctx, debugger.BankCPU, req.ScreenAddr, min(1000, 0x10000-int(req.ScreenAddr))); err == nil {
			o.Screen = sm.Data
		}
		if cm, err := d.sess.ReadMemory(ctx, debugger.BankIO, 0xD800, 1000); err == nil {
			o.Color = cm.Data
		}
	}
	snap.Gfx = memgfx.Render(mv.Data, o)
}
