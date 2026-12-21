package ide

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
)

// MaxExactWriteBytes is the largest range the heat map counts exactly. The
// debugger sets one watchpoint per byte and VICE tests every memory access
// against all of them, so the size is capped.
const MaxExactWriteBytes = debugger.MaxWriteCountBytes

// ParseWriteRange reads the range of the exact write count: an address
// (one byte), "a-b", "a..b" or "a+n", as a watchpoint is typed, without the
// access letter. The range is at most MaxExactWriteBytes long.
func ParseWriteRange(in *debuginfo.Info, text string) (start, end uint16, err error) {
	text = strings.TrimSpace(text)
	if len(text) > 200 {
		return 0, 0, msgErr("watch_syntax", "expected: [r|w|x] address, range (a-b) or label")
	}
	if f := strings.Fields(text); len(f) != 1 {
		return 0, 0, msgErr("watch_syntax", "expected: [r|w|x] address, range (a-b) or label")
	}
	spec, err := ParseWatch(in, "w "+text)
	if err != nil {
		return 0, 0, err
	}
	if spec.Len > MaxExactWriteBytes {
		n := strconv.Itoa(spec.Len)
		return 0, 0, msgErr("xw_size", fmt.Sprintf("the range is %d bytes, at most %d", spec.Len, MaxExactWriteBytes), n, strconv.Itoa(MaxExactWriteBytes))
	}
	return spec.Addr, spec.Addr + uint16(spec.Len-1), nil
}

// writeCountState is the exact write count of the heat map: what the user
// wants, what VICE holds, and the counts of earlier runs of the same range
// (the watchpoints are removed whenever the layer is not shown, and the counts
// go on from there when it is shown again).
type writeCountState struct {
	mu   sync.Mutex // the fields below
	run  sync.Mutex // serialises reconcile
	want bool
	wLo  uint16
	wHi  uint16

	active bool
	aLo    uint16
	aHi    uint16
	gen    uint64                // grows at every start, so a read can tell it saw the same count
	lost   bool                  // the session dropped the count (a new emulator refused it)
	read   *debugger.WriteCounts // the last counts read of generation gen

	base   []uint64
	baseLo uint16
	reset  bool   // drop the counts and count again
	err    string // why the count could not start or read
	failLo uint16 // the range that failed to start (while err is set)
	failHi uint16
}

// WatchWrites asks for the exact write count of start..end to run (on) or not.
// It returns at once; the watchpoints are set or removed in the background,
// and a program that runs is paused for those commands only. A range that is
// too large is refused. The UI calls it again and again with what it wants
// (the layer is on and shown), so it does nothing when the state is as asked.
// Watchpoints exist only while the layer is wanted: turn it off when it is
// not shown.
func (d *Debug) WatchWrites(on bool, start, end uint16) error {
	if on && (end < start || int(end)-int(start)+1 > MaxExactWriteBytes) {
		return msgErr("xw_size", fmt.Sprintf("the range is too large, at most %d bytes", MaxExactWriteBytes),
			strconv.Itoa(int(end)-int(start)+1), strconv.Itoa(MaxExactWriteBytes))
	}
	d.mu.Lock()
	closed := d.closed
	d.mu.Unlock()
	w := &d.heat.wr
	w.mu.Lock()
	if closed {
		on = false
	}
	if !on {
		w.err, w.lost = "", false
	}
	if on && !w.want && (w.err != "" || w.lost) && w.failLo == start && w.failHi == end {
		w.mu.Unlock() // it failed just now: do not try again every frame
		return nil
	}
	changed := w.want != on || (on && (w.wLo != start || w.wHi != end))
	w.want = on
	if on {
		w.wLo, w.wHi = start, end
	}
	w.mu.Unlock()
	if changed {
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			d.reconcileWrites()
		}()
	}
	return nil
}

// ExactWritesActive reports whether VICE holds the write watchpoints.
func (d *Debug) ExactWritesActive() bool {
	w := &d.heat.wr
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.active
}

// reconcileWrites makes VICE's watchpoints what the user wants. It blocks for
// the commands; calls are serialised.
func (d *Debug) reconcileWrites() {
	w := &d.heat.wr
	w.run.Lock()
	defer w.run.Unlock()
	for {
		w.mu.Lock()
		stop := w.active && (!w.want || w.reset || w.wLo != w.aLo || w.wHi != w.aHi)
		start := !w.active && w.want && !w.reset
		lo, hi := w.wLo, w.wHi
		w.mu.Unlock()
		switch {
		case stop:
			ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
			out, err := d.sess.StopWriteCount(ctx)
			cancel()
			w.mu.Lock()
			w.active = false // the session removes them even when it cannot read
			sameRange := w.aLo == w.wLo && w.aHi == w.wHi
			if w.reset || !sameRange {
				w.base, w.reset = nil, false
			} else if out != nil {
				w.base = addCounts(w.base, out.Counts)
				w.baseLo = out.Start
			}
			if err != nil {
				w.err = clipErr(err)
			}
			w.mu.Unlock()
			d.heat.mu.Lock()
			d.applyWritesLocked(nil)
			d.heat.mu.Unlock()
		case start:
			ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
			err := d.sess.StartWriteCount(ctx, lo, hi)
			cancel()
			w.mu.Lock()
			if err != nil {
				w.err, w.want, w.failLo, w.failHi = clipErr(err), false, lo, hi
			} else {
				w.active, w.aLo, w.aHi, w.lost, w.read = true, lo, hi, false, nil
				w.gen++
				if w.base != nil && (w.baseLo != lo || len(w.base) != int(hi)-int(lo)+1) {
					w.base = nil
				}
			}
			w.mu.Unlock()
		default:
			w.mu.Lock()
			if w.reset { // nothing runs: the reset is just the dropped counts
				w.base, w.reset = nil, false
			}
			w.mu.Unlock()
			return
		}
	}
}

func clipErr(err error) string {
	if errors.Is(err, debugger.ErrExited) {
		return "the emulator has ended"
	}
	return clip(err.Error())
}

// addCounts adds b to a (a nil a is zero); the longer one decides the length.
func addCounts(a, b []uint64) []uint64 {
	n := max(len(a), len(b))
	out := make([]uint64, n)
	copy(out, a)
	for i, v := range b {
		out[i] += v
	}
	return out
}

// stopWrites removes the watchpoints and waits for it (the end of a session).
func (d *Debug) stopWrites() {
	w := &d.heat.wr
	w.mu.Lock()
	w.want = false
	w.mu.Unlock()
	d.reconcileWrites()
}

// resetWrites drops the exact write counts; a running count starts again.
func (d *Debug) resetWrites() {
	w := &d.heat.wr
	w.mu.Lock()
	w.reset = true
	w.mu.Unlock()
	d.reconcileWrites()
}

// applyWritesLocked puts the counts into the heat map: base plus the counts
// of the running watchpoints (cur, nil when none). The caller holds heat.mu.
func (d *Debug) applyWritesLocked(cur *debugger.WriteCounts) {
	w := &d.heat.wr
	w.mu.Lock()
	base, lo := w.base, w.baseLo
	if cur != nil {
		lo = cur.Start
		base = addCounts(base, cur.Counts)
	}
	w.mu.Unlock()
	d.heat.m.SetExactWrites(lo, base)
}

// fetchExactWrites reads the counts of the running watchpoints into the map,
// and reports why the count is not running when it should.
func (d *Debug) fetchExactWrites(ctx context.Context, snap *Snapshot) {
	w := &d.heat.wr
	w.mu.Lock()
	active, gen := w.active, w.gen
	w.mu.Unlock()
	var cur *debugger.WriteCounts
	if active {
		var err error
		if cur, err = d.sess.WriteCounts(ctx); err != nil {
			snap.fail(WantHeat, err)
		} else if cur == nil {
			d.writesLost(gen)
		} else {
			w.mu.Lock()
			if w.active && w.gen == gen {
				w.read = cur
			}
			w.mu.Unlock()
		}
	}
	d.heat.mu.Lock()
	d.applyWritesLocked(cur)
	d.heat.mu.Unlock()
	w.mu.Lock()
	errText, lost := w.err, w.lost
	w.mu.Unlock()
	snap.XWLost = lost
	if errText != "" {
		snap.fail(WantHeat, errors.New(errText))
	}
}

// writesLost notes that the session no longer counts although the count of
// generation gen was started: a new emulator (Rebind, a restart by Apply
// Changes) refused the watchpoints. The count is marked off, so the layer
// does not stand still without a word, and the user is told to turn it off
// and on; the counts so far stay. Turning the layer off and on again starts it.
func (d *Debug) writesLost(gen uint64) {
	w := &d.heat.wr
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.active || w.gen != gen {
		return // stopped or started again meanwhile
	}
	w.active, w.lost, w.want = false, true, false
	w.failLo, w.failHi = w.aLo, w.aHi
	if r := w.read; r != nil {
		w.base, w.baseLo = addCounts(w.base, r.Counts), r.Start
	}
	w.read = nil
}
