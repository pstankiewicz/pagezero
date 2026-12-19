package debugger

import (
	"sync"
	"testing"
	"time"
)

// A watch the next run replaces must stop reading the client's events and
// take its checkpoints out; one that is only closed takes the events the
// new watch waits for, and the new run's errors are never reported.

func (f *fakeVICE) nCPs() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.cps)
}

func closedWithin(ch <-chan struct{}, d time.Duration) bool {
	select {
	case <-ch:
		return true
	case <-time.After(d):
		return false
	}
}

func TestMachineWatchReleaseHandsOver(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	loaded := [][2]uint16{{0x0801, 0x08FF}}
	ch1 := make(chan MachineEvent, 4)
	w1, err := WatchMachine(ctxT(t, 5*time.Second), c, MachineWatchOptions{Loaded: loaded, Notify: func(ev MachineEvent) { ch1 <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	if f.nCPs() == 0 {
		t.Fatal("no checkpoints")
	}
	if err := w1.Release(ctxT(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if !closedWithin(w1.Done(), time.Second) {
		t.Fatal("the released watch still reads events")
	}
	if n := f.nCPs(); n != 0 {
		t.Fatalf("%d checkpoints left", n)
	}
	if err := w1.Release(ctxT(t, 5*time.Second)); err != nil {
		t.Fatalf("second release: %v", err)
	}

	ch2 := make(chan MachineEvent, 4)
	w2, err := WatchMachine(ctxT(t, 5*time.Second), c, MachineWatchOptions{Loaded: loaded, Notify: func(ev MachineEvent) { ch2 <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	defer w2.Close()
	f.poke(0x0880, 0x02) // JAM
	f.stopPlain(0x0880)
	select {
	case ev := <-ch2:
		if ev.Kind != MachineJAM || ev.PC != 0x0880 {
			t.Fatalf("event %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the new watch saw nothing")
	}
	select {
	case ev := <-ch1:
		t.Fatalf("the released watch reported %+v", ev)
	default:
	}
}

// A stop being handled finishes before the watch lets go; a release that
// cannot wait that long says so.
func TestMachineWatchReleaseWaitsForAStop(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	var mu sync.Mutex
	w, err := WatchMachine(ctxT(t, 5*time.Second), c, MachineWatchOptions{Loaded: [][2]uint16{{0x0801, 0x08FF}}, Lock: &mu})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	f.poke(0x0880, 0x02)
	f.stopPlain(0x0880) // the watch handles it under mu
	time.Sleep(100 * time.Millisecond)
	if err := w.Release(ctxT(t, 200*time.Millisecond)); err == nil {
		t.Fatal("released while a stop was being handled")
	}
	mu.Unlock()
	if err := w.Release(ctxT(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if n := f.nCPs(); n != 0 {
		t.Fatalf("%d checkpoints left", n)
	}
}

func TestBasicWatchReleaseHandsOver(t *testing.T) {
	f := newFake(t)
	c := f.client(t)
	ch1 := make(chan BasicRunEvent, 4)
	w1, err := WatchBasic(ctxT(t, 5*time.Second), c, BasicWatchOptions{Notify: func(ev BasicRunEvent) { ch1 <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	if err := w1.Release(ctxT(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if !closedWithin(w1.Done(), time.Second) {
		t.Fatal("the released watch still reads events")
	}
	if n := f.nCPs(); n != 0 {
		t.Fatalf("%d checkpoints left", n)
	}

	ch2 := make(chan BasicRunEvent, 4)
	w2, err := WatchBasic(ctxT(t, 5*time.Second), c, BasicWatchOptions{Notify: func(ev BasicRunEvent) { ch2 <- ev }})
	if err != nil {
		t.Fatal(err)
	}
	defer w2.Close()
	basicMem(f, 30)
	f.mu.Lock()
	f.regs[rX] = 11
	f.mu.Unlock()
	f.hit(0xA437, w2.errC)
	if ev := waitEvent(t, ch2); ev.Kind != BasicRunError || ev.Err != 11 || ev.Line != 30 {
		t.Fatalf("event %+v", ev)
	}
	select {
	case ev := <-ch1:
		t.Fatalf("the released watch reported %+v", ev)
	default:
	}
}
