package ide

import (
	"context"
	"errors"
	"testing"
	"time"

	"pagezero/internal/heat"
)

func TestParseWriteRange(t *testing.T) {
	ok := []struct {
		in         string
		start, end uint16
	}{
		{"$c000", 0xC000, 0xC000},
		{"$c000-$c003", 0xC000, 0xC003},
		{"$0400..$043f", 0x0400, 0x043F},
		{"$0400+8", 0x0400, 0x0407},
		{"  $d020  ", 0xD020, 0xD020},
		{"$0400+64", 0x0400, 0x043F},
	}
	for _, c := range ok {
		s, e, err := ParseWriteRange(nil, c.in)
		if err != nil || s != c.start || e != c.end {
			t.Errorf("%q: %04x-%04x %v", c.in, s, e, err)
		}
	}
	for _, in := range []string{"", "$0400+65", "$0400-$04ff", "$c010-$c000", "nope", "$c000 $c001", "$ffff+2", "rw $c000"} {
		if _, _, err := ParseWriteRange(nil, in); err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
	var me *MsgError
	_, _, err := ParseWriteRange(nil, "$0400+65")
	if !errors.As(err, &me) || me.Key != "xw_size" || len(me.Args) != 2 || me.Args[1] != "64" {
		t.Errorf("%v", err)
	}
}

func TestWatchWritesRefusesALargeRange(t *testing.T) {
	d, fake := heatLayerDebug(t)
	if err := d.WatchWrites(true, 0x0400, 0x0400+MaxExactWriteBytes); err == nil {
		t.Fatal("a range of 65 bytes was accepted")
	}
	if err := d.WatchWrites(true, 0x0410, 0x0400); err == nil {
		t.Fatal("a backwards range was accepted")
	}
	if fake.Count("StartWriteCount") != 0 {
		t.Fatal("the session was asked")
	}
}

// The watchpoints are set when the layer is wanted, counted at every stop,
// removed when it is not wanted and kept apart from the sampled layers; the
// counts of one range go on after a pause of the layer.
func TestExactWritesLayer(t *testing.T) {
	d, fake := heatLayerDebug(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.WatchWrites(true, 0xC000, 0xC002); err != nil {
		t.Fatal(err)
	}
	waitCond(t, "watchpoints set", fake.WriteCountActive)
	waitCond(t, "marked active", d.ExactWritesActive)
	fake.SetWriteCounts(100, 0, 7)
	req := Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactWrites}}
	snap := d.Fetch(ctx, req)
	if snap.Errs[WantHeat] != "" || snap.HeatTotal != 107 {
		t.Fatalf("total %d, errs %v", snap.HeatTotal, snap.Errs)
	}
	if c := d.HeatAt(0xC000); !c.InExactWrites || c.ExactWrite != 100 {
		t.Errorf("%+v", c)
	}
	// the same wish again changes nothing
	_ = d.WatchWrites(true, 0xC000, 0xC002)
	time.Sleep(20 * time.Millisecond)
	if fake.Count("StartWriteCount") != 1 {
		t.Errorf("%d starts", fake.Count("StartWriteCount"))
	}
	// not wanted: the watchpoints go, the counts so far stay on the map
	_ = d.WatchWrites(false, 0, 0)
	waitCond(t, "watchpoints removed", func() bool { return !fake.WriteCountActive() })
	snap = d.Fetch(ctx, req)
	if snap.HeatTotal != 107 || d.HeatAt(0xC002).ExactWrite != 7 {
		t.Errorf("after removal: total %d %+v", snap.HeatTotal, d.HeatAt(0xC002))
	}
	// wanted again, same range: the counts go on
	_ = d.WatchWrites(true, 0xC000, 0xC002)
	waitCond(t, "watchpoints set again", fake.WriteCountActive)
	fake.SetWriteCounts(1, 0, 0)
	snap = d.Fetch(ctx, req)
	if snap.HeatTotal != 108 {
		t.Errorf("continued total %d", snap.HeatTotal)
	}
	// another range starts from zero
	_ = d.WatchWrites(true, 0xC010, 0xC011)
	waitCond(t, "new range", func() bool { return fake.WriteCountActive() && fake.WriteCountStart() == 0xC010 })
	snap = d.Fetch(ctx, req)
	if snap.HeatTotal != 0 || d.HeatAt(0xC000).InExactWrites {
		t.Errorf("new range: total %d %+v", snap.HeatTotal, d.HeatAt(0xC000))
	}
	// a reset drops the counts and counts again
	fake.SetWriteCounts(9, 9)
	snap = d.Fetch(ctx, req)
	if snap.HeatTotal != 18 {
		t.Fatalf("total %d", snap.HeatTotal)
	}
	starts := fake.Count("StartWriteCount")
	snap = d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactWrites, Reset: true}})
	if snap.HeatTotal != 0 || fake.Count("StartWriteCount") != starts+1 || !fake.WriteCountActive() {
		t.Errorf("reset: total %d, %d starts", snap.HeatTotal, fake.Count("StartWriteCount"))
	}
}

// A session that ends leaves no watchpoints behind.
func TestExactWritesAreRemovedOnClose(t *testing.T) {
	d, fake := heatLayerDebug(t)
	if err := d.WatchWrites(true, 0xC000, 0xC003); err != nil {
		t.Fatal(err)
	}
	waitCond(t, "watchpoints set", fake.WriteCountActive)
	d.Close()
	if fake.WriteCountActive() {
		t.Fatal("watchpoints left after Close")
	}
	if fake.Count("StopWriteCount") == 0 {
		t.Fatal("never removed")
	}
	// asking again after Close sets nothing
	_ = d.WatchWrites(true, 0xC000, 0xC003)
	time.Sleep(20 * time.Millisecond)
	if fake.WriteCountActive() {
		t.Fatal("set after Close")
	}
}

// A refused start is shown once and not retried at every frame.
func TestExactWritesFailureIsShownAndNotRetried(t *testing.T) {
	d, fake := heatLayerDebug(t)
	fake.WCErr = errors.New("VICE refuses")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = d.WatchWrites(true, 0xC000, 0xC003)
	waitCond(t, "the refusal", func() bool { return fake.Count("StartWriteCount") == 1 })
	time.Sleep(20 * time.Millisecond)
	for i := 0; i < 5; i++ {
		_ = d.WatchWrites(true, 0xC000, 0xC003)
	}
	time.Sleep(20 * time.Millisecond)
	if n := fake.Count("StartWriteCount"); n != 1 {
		t.Errorf("%d attempts", n)
	}
	snap := d.Fetch(ctx, Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactWrites}})
	if snap.Errs[WantHeat] == "" {
		t.Error("the refusal is not shown")
	}
	if snap.Heat == nil {
		t.Error("the image is lost")
	}
}

// A count the session dropped (a new emulator refused the watchpoints) is
// marked off with a message instead of standing still; the counts so far
// stay, and turning the layer off and on starts it again (audit 47, A47-P5).
func TestExactWritesLostCountIsReported(t *testing.T) {
	d, fake := heatLayerDebug(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.WatchWrites(true, 0xC000, 0xC001); err != nil {
		t.Fatal(err)
	}
	waitCond(t, "marked active", d.ExactWritesActive)
	fake.SetWriteCounts(4, 1)
	req := Request{Want: WantHeat, Heat: HeatRequest{Mode: heat.ModeExactWrites}}
	if snap := d.Fetch(ctx, req); snap.XWLost || snap.HeatTotal != 5 {
		t.Fatalf("lost %v total %d", snap.XWLost, snap.HeatTotal)
	}
	fake.DropWriteCount()
	snap := d.Fetch(ctx, req)
	if !snap.XWLost || d.ExactWritesActive() || snap.HeatTotal != 5 {
		t.Fatalf("lost %v active %v total %d", snap.XWLost, d.ExactWritesActive(), snap.HeatTotal)
	}
	// The UI keeps asking for the same range: no retry every frame.
	_ = d.WatchWrites(true, 0xC000, 0xC001)
	time.Sleep(20 * time.Millisecond)
	if n := fake.Count("StartWriteCount"); n != 1 {
		t.Fatalf("%d starts", n)
	}
	if snap := d.Fetch(ctx, req); !snap.XWLost {
		t.Fatal("the message went away by itself")
	}
	// Off and on: the count starts again and goes on from the counts so far.
	_ = d.WatchWrites(false, 0, 0)
	_ = d.WatchWrites(true, 0xC000, 0xC001)
	waitCond(t, "started again", d.ExactWritesActive)
	fake.SetWriteCounts(1, 0)
	if snap := d.Fetch(ctx, req); snap.XWLost || snap.HeatTotal != 6 {
		t.Fatalf("lost %v total %d", snap.XWLost, snap.HeatTotal)
	}
}
