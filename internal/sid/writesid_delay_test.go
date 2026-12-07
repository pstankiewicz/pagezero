package sid

import (
	"testing"
	"time"
)

func TestDelayedWritesWaitOneFrameAfterTheOnesBeforeThem(t *testing.T) {
	factory, chips := fakeFactory()
	e, err := NewEngine(SilentTune(ClockOnlyPAL, ModelUnknown), Config{NewChip: factory})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	o := newFakeOut()
	p, err := NewPlayer(e, o)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, p, o, 3)
	// Gate off now, the new note one frame later; a third write is cancelled.
	if err := p.WriteSID(0, 4, 0x40); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteSIDAfter(0, 4, 0x41, 1, 7); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteSIDAfter(0, 0, 0x99, 1, 8); err != nil {
		t.Fatal(err)
	}
	p.CancelWrites(8)
	waitFrames(t, p, o, int(p.frame.Load())+6)
	w := (*chips)[0].writesTo(4)
	if len(w) != 2 || w[0].Val != 0x40 || w[1].Val != 0x41 {
		t.Fatalf("writes to the control register: %v", w)
	}
	gap := int64(w[1].Cycle) - int64(w[0].Cycle)
	frame := int64(e.m.frameCyc)
	if gap < frame*9/10 || gap > frame*12/10 {
		t.Errorf("the second write came %d cycles after the first, a frame is %d", gap, frame)
	}
	if len((*chips)[0].writesTo(0)) != 0 {
		t.Error("a cancelled write was made")
	}
	// A tag 0 write is never cancelled by CancelWrites(0).
	p.CancelWrites(0)
}

func TestDelayedWritesAreImmediateWhileNotPlaying(t *testing.T) {
	factory, chips := fakeFactory()
	e, err := NewEngine(SilentTune(ClockUnknown, ModelUnknown), Config{NewChip: factory})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	p, err := NewPlayer(e, newFakeOut())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	p.Pause()
	if err := p.WriteSIDAfter(0, 1, 0x55, 5, 1); err != nil {
		t.Fatal(err)
	}
	if w := (*chips)[0].writesTo(1); len(w) != 1 {
		t.Fatalf("writes while paused: %v", w)
	}
	if err := p.WriteSIDAfter(0, 1, 0x55, 101, 1); err == nil {
		t.Error("a delay of 101 frames")
	}
}

// A batch of WriteSIDs reaches the chip between the same two frames, however
// the goroutine that plays is timed against the caller: the SID keyboard
// writes a note as one batch so no frame plays a half-written voice.
func TestWriteSIDsIsOneBatch(t *testing.T) {
	factory, chips := fakeFactory()
	e, err := NewEngine(SilentTune(ClockOnlyPAL, ModelUnknown), Config{NewChip: factory})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	o := newFakeOut()
	p, err := NewPlayer(e, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	const batches, regs = 200, 21
	ws := make([]RegWrite, regs)
	for n := 1; n <= batches; n++ {
		for r := range ws {
			ws[r] = RegWrite{Reg: byte(r), Val: byte(n)}
		}
		if err := p.WriteSIDs(ws); err != nil {
			t.Fatal(err)
		}
		o.drain()
		time.Sleep(50 * time.Microsecond)
	}
	waitFrames(t, p, o, int(p.frame.Load())+3)
	p.Stop()
	cycle := map[byte]uint64{}
	count := map[byte]int{}
	for _, w := range (*chips)[0].writes {
		if w.Reg >= regs {
			continue
		}
		if c, ok := cycle[w.Val]; ok && c != w.Cycle {
			t.Fatalf("batch %d was split: cycle %d and %d", w.Val, c, w.Cycle)
		}
		cycle[w.Val] = w.Cycle
		count[w.Val]++
	}
	for n := 1; n <= batches; n++ {
		if count[byte(n)] != regs {
			t.Fatalf("batch %d: %d writes, want %d", n, count[byte(n)], regs)
		}
	}
	// A bad write anywhere queues nothing of the batch.
	if err := p.WriteSIDs([]RegWrite{{Reg: 1}, {Reg: 32}}); err == nil {
		t.Error("a write to register 32")
	}
}
