package ide

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"

	"pagezero/internal/ide/idetest"
)

// gatedSession blocks every memory write until gate is closed and records
// the writes in order; a write at panicAt panics, one at failAt fails.
type gatedSession struct {
	*idetest.Session
	gate    chan struct{}
	mu      sync.Mutex
	writes  []memJob
	panicAt int
	failAt  int
}

func (g *gatedSession) WriteMemory(ctx context.Context, bank string, addr uint16, data []byte) error {
	<-g.gate
	if int(addr) == g.panicAt {
		panic("bad")
	}
	if int(addr) == g.failAt {
		return errors.New("boom")
	}
	g.mu.Lock()
	g.writes = append(g.writes, memJob{addr, append([]byte(nil), data...)})
	g.mu.Unlock()
	return nil
}

func (g *gatedSession) got() []memJob {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]memJob(nil), g.writes...)
}

// The memory writes of the debugger keep their order, end the worker when
// the queue is empty, survive a failing and a panicking write, merge writes
// that wait for the same bytes and refuse writes past the bound with a
// message (audit 47, A47-P4).
func TestDebugWritesAreOrderedMergedAndBounded(t *testing.T) {
	g := &gatedSession{Session: idetest.New(), gate: make(chan struct{}), panicAt: -1, failAt: -1}
	d := &Debug{sess: g, notify: func() {}}
	base := runtime.NumGoroutine()

	// The first write is taken and blocks; 1000 edits of one byte wait.
	d.WriteMemory(0x1000, []byte{0})
	waitCond(t, "the worker", func() bool { d.wmu.Lock(); defer d.wmu.Unlock(); return d.wqueue.len() == 0 })
	for i := range 1000 {
		d.WriteMemory(0x2000, []byte{byte(i)})
	}
	d.WriteMemory(0x2001, []byte{0xAA}) // touches the waiting one: merged
	d.wmu.Lock()
	n := d.wqueue.len()
	d.wmu.Unlock()
	if n != 1 {
		t.Fatalf("%d jobs wait, want 1", n)
	}
	// Distinct ranges fill the queue: the one over the bound is refused.
	for i := range maxMemJobs {
		d.WriteMemory(uint16(0x4000+2*i), []byte{1})
	}
	d.mu.Lock()
	busy := d.err
	d.mu.Unlock()
	if busy == "" || !errors.Is(d.lastErr(), ErrWritesBusy) {
		t.Fatalf("no busy error: %q", busy)
	}
	close(g.gate)
	waitCond(t, "all writes", func() bool { return len(g.got()) == 2+maxMemJobs-1 })
	w := g.got()
	if w[0].addr != 0x1000 || w[1].addr != 0x2000 || !bytes.Equal(w[1].data, []byte{byte(999 % 256), 0xAA}) {
		t.Fatalf("first writes %+v %+v", w[0], w[1])
	}
	for i, j := range w[2:] {
		if j.addr != uint16(0x4000+2*i) {
			t.Fatalf("write %d at $%04X", i, j.addr)
		}
	}
	waitCond(t, "the worker to end", func() bool {
		d.wmu.Lock()
		defer d.wmu.Unlock()
		return !d.wactive && d.wqueue.len() == 0 && runtime.NumGoroutine() <= base
	})

	// A failure and a panic show an error and the next write still runs.
	g.failAt, g.panicAt = 0x5000, 0x5100
	d.WriteMemory(0x5000, []byte{1})
	d.WriteMemory(0x5100, []byte{1})
	d.WriteMemory(0x5200, []byte{1})
	waitCond(t, "the write after a failure", func() bool { w := g.got(); return w[len(w)-1].addr == 0x5200 })
}

// memQueue merges only what keeps the result: a write between two writes of
// the same bytes that overlaps them keeps its place.
func TestMemQueueKeepsTheOrderOfOverlappingWrites(t *testing.T) {
	var q memQueue
	_ = q.add(0x100, []byte{1, 1, 1, 1}) // $100-$103
	_ = q.add(0x200, []byte{9})          // apart
	_ = q.add(0x102, []byte{2, 2, 2})    // overlaps the first: merged into it
	if q.len() != 2 {
		t.Fatalf("%d jobs", q.len())
	}
	_ = q.add(0x1FF, []byte{3, 3}) // overlaps $200: merged into that one, not moved before it
	_ = q.add(0x200, []byte{4})
	if q.len() != 2 {
		t.Fatalf("%d jobs", q.len())
	}
	j, _ := q.next()
	if j.addr != 0x100 || !bytes.Equal(j.data, []byte{1, 1, 2, 2, 2}) {
		t.Fatalf("%+v", j)
	}
	j, _ = q.next()
	if j.addr != 0x1FF || !bytes.Equal(j.data, []byte{3, 4}) {
		t.Fatalf("%+v", j)
	}
	if _, ok := q.next(); ok || q.bytes != 0 {
		t.Fatalf("left %d bytes", q.bytes)
	}
	// The byte bound refuses a write that does not fit.
	for i := range 16 {
		if err := q.add(uint16(i)<<12, make([]byte, 0x1000)); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	_ = q.next
	big := make([]byte, 0xFFFF)
	if err := q.add(0, big[:1]); err != nil {
		t.Fatalf("a merged byte was refused: %v", err)
	}
	q2 := memQueue{bytes: maxMemBytes}
	if err := q2.add(0, []byte{1}); !errors.Is(err, ErrWritesBusy) {
		t.Fatalf("%v", err)
	}
}
