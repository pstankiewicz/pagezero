package sfx

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeOut is an output that plays in real time: what it was given is
// "played" at 48000 samples a second from Start.
type fakeOut struct {
	mu      sync.Mutex
	written int64
	began   time.Time
	started atomic.Bool
	stopped atomic.Bool
}

func (f *fakeOut) SampleRate() int { return 48000 }
func (f *fakeOut) Channels() int   { return 1 }
func (f *fakeOut) Write(s []int16) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.written += int64(len(s))
	return len(s)
}
func (f *fakeOut) Buffered() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	played := int64(0)
	if f.started.Load() {
		played = int64(time.Since(f.began).Seconds() * 48000)
	}
	return int(max(f.written-played, 0))
}
func (f *fakeOut) Clear() {}
func (f *fakeOut) Start() error {
	f.mu.Lock()
	f.began = time.Now()
	f.mu.Unlock()
	f.started.Store(true)
	return nil
}
func (f *fakeOut) Pause() {}
func (f *fakeOut) Stop()  { f.stopped.Store(true) }

func TestAuditionPlaysOnceAndCloses(t *testing.T) {
	out := &fakeOut{}
	b := bank()
	a, err := StartAudition(b, 2, ClockPAL, out) // blip, 6 frames
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for a.Poll() {
		if time.Now().After(deadline) {
			a.Stop()
			t.Fatal("the audition did not end")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !out.started.Load() || !out.stopped.Load() {
		t.Errorf("started %v stopped %v", out.started.Load(), out.stopped.Load())
	}
	if out.written == 0 {
		t.Error("no audio was written")
	}
	if a.Frame() != Frames(b.Effects[2]) {
		t.Errorf("frame %d", a.Frame())
	}
	a.Stop() // twice is fine
	if _, err := StartAudition(b, 9, ClockPAL, &fakeOut{}); err == nil {
		t.Error("an effect that does not exist")
	}
}

func TestAuditionStopEarly(t *testing.T) {
	out := &fakeOut{}
	e := boom() // 30 frames
	a, err := StartAudition(&Bank{Effects: []Effect{e}}, 0, ClockNTSC, out)
	if err != nil {
		t.Fatal(err)
	}
	a.Stop()
	if !out.stopped.Load() {
		t.Error("the output was not closed")
	}
	if a.Poll() {
		t.Error("playing after Stop")
	}
}
