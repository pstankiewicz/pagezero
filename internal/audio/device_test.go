//go:build cgo

package audio

import (
	"math"
	"os"
	"sync"
	"testing"
	"time"
)

func newNull(t *testing.T, cfg Config) *Device {
	t.Helper()
	cfg.Backend = BackendNull
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func seq(n, from int) []int16 {
	s := make([]int16, n)
	for i := range s {
		s[i] = int16(from + i)
	}
	return s
}

func TestVersion(t *testing.T) {
	if v := Version(); v != "0.11.26" {
		t.Errorf("miniaudio %q", v)
	}
}

func TestNewTouchesNoHardware(t *testing.T) {
	d := newNull(t, Config{})
	if d.Running() {
		t.Error("running after New")
	}
	if d.Free() != 8192 || d.Buffered() != 0 {
		t.Errorf("free %d buffered %d", d.Free(), d.Buffered())
	}
}

func TestRingKeepsOrderAcrossTheWrap(t *testing.T) {
	d := newNull(t, Config{RingFrames: 256})
	next, want := 0, 0
	out := make([]int16, 100)
	for round := 0; round < 40; round++ {
		n := d.Write(seq(70, next))
		next += n
		got := d.readForTest(out[:60])
		for i := 0; i < got; i++ {
			if out[i] != int16(want) {
				t.Fatalf("round %d: sample %d is %d, want %d", round, i, out[i], want)
			}
			want++
		}
	}
	if want == 0 {
		t.Fatal("nothing was read")
	}
}

func TestRingFullAndPartialWrite(t *testing.T) {
	d := newNull(t, Config{RingFrames: 256})
	if n := d.Write(seq(300, 0)); n != 256 {
		t.Fatalf("wrote %d into a ring of 256", n)
	}
	if d.Free() != 0 || d.Buffered() != 256 {
		t.Errorf("free %d buffered %d", d.Free(), d.Buffered())
	}
	if n := d.Write(seq(10, 0)); n != 0 {
		t.Errorf("wrote %d into a full ring", n)
	}
	out := make([]int16, 100)
	if n := d.readForTest(out); n != 100 || out[0] != 0 || out[99] != 99 {
		t.Errorf("read %d: %d..%d", n, out[0], out[99])
	}
	if n := d.Write(seq(300, 1000)); n != 100 {
		t.Errorf("wrote %d into 100 free", n)
	}
	d.Write(nil)
	// Reading more than is there zero-fills.
	big := make([]int16, 400)
	for i := range big {
		big[i] = 7
	}
	if n := d.readForTest(big); n != 256 || big[256] != 0 || big[399] != 0 {
		t.Errorf("read %d, tail %d", n, big[399])
	}
}

func TestStereoWritesWholeFrames(t *testing.T) {
	d := newNull(t, Config{RingFrames: 256, Channels: 2})
	if d.Channels() != 2 {
		t.Fatal("channels")
	}
	if n := d.Write(seq(7, 0)); n != 6 {
		t.Errorf("wrote %d samples of 7 into a stereo ring, want 6", n)
	}
	out := make([]int16, 5)
	if n := d.readForTest(out); n != 4 {
		t.Errorf("read %d samples of 5 from stereo, want 4", n)
	}
}

func TestClearWhileStopped(t *testing.T) {
	d := newNull(t, Config{})
	d.Write(seq(500, 0))
	d.Clear()
	if d.Buffered() != 0 || d.Free() != 8192 {
		t.Errorf("buffered %d after Clear", d.Buffered())
	}
}

// One writer and one reader on separate goroutines, as in use. Run with
// -race: the Go side must not touch the ring unsafely.
func TestConcurrentWriterAndReader(t *testing.T) {
	d := newNull(t, Config{RingFrames: 1024})
	const total = 200000
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sent := 0
		for sent < total {
			n := 333
			if total-sent < n {
				n = total - sent
			}
			sent += d.Write(seq(n, sent))
			time.Sleep(10 * time.Microsecond)
		}
	}()
	got, buf := 0, make([]int16, 257)
	deadline := time.Now().Add(20 * time.Second)
	for got < total && time.Now().Before(deadline) {
		n := d.readForTest(buf)
		for i := 0; i < n; i++ {
			if buf[i] != int16(got+i) {
				t.Fatalf("sample %d is %d, want %d", got+i, buf[i], int16(got+i))
			}
		}
		got += n
	}
	wg.Wait()
	if got != total {
		t.Fatalf("read %d of %d", got, total)
	}
}

// The null backend has a real callback thread: start it, let it drain the
// ring at the pace of time, pause, stop.
func TestNullBackendDrainsTheRing(t *testing.T) {
	d := newNull(t, Config{})
	d.Write(seq(4800, 0)) // 100 ms
	if err := d.Start(); err != nil {
		t.Skipf("the null backend does not start here: %v", err)
	}
	if !d.Running() {
		t.Fatal("not running after Start")
	}
	time.Sleep(60 * time.Millisecond)
	if b := d.Buffered(); b >= 4800 || b < 0 {
		t.Errorf("buffered %d: the callback did not take samples", b)
	}
	d.Pause()
	if d.Running() {
		t.Error("running after Pause")
	}
	frozen := d.Buffered()
	time.Sleep(60 * time.Millisecond)
	if d.Buffered() != frozen {
		t.Error("samples taken while paused")
	}
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if d.Buffered() != 0 {
		t.Errorf("buffered %d after the ring should be drained", d.Buffered())
	}
	if d.Underruns() == 0 {
		t.Error("no underrun counted after the ring ran dry")
	}
	d.Stop()
	if d.Running() {
		t.Error("running after Stop")
	}
	// Stop then Start again reopens.
	d.Write(seq(480, 0))
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	d.Stop()
	d.Stop() // twice is fine
	d.Close()
	d.Close()
	if d.Write(seq(4, 0)) != 0 || d.Free() != 0 || d.Start() == nil {
		t.Error("a closed device accepts calls")
	}
}

func TestClearWhileRunning(t *testing.T) {
	d := newNull(t, Config{})
	d.Write(seq(8000, 0))
	if err := d.Start(); err != nil {
		t.Skip(err)
	}
	d.Clear()
	time.Sleep(80 * time.Millisecond)
	if b := d.Buffered(); b != 0 {
		t.Errorf("buffered %d after Clear on a running device", b)
	}
	d.Stop()
}

// PAGEZERO_AUDIO_TESTS=1 plays one second of a 440 Hz tone on the real
// output. It is opt-in: it makes noise and needs a sound device.
func TestRealDevicePlaysOneSecond(t *testing.T) {
	if os.Getenv("PAGEZERO_AUDIO_TESTS") != "1" {
		t.Skip("set PAGEZERO_AUDIO_TESTS=1 to play a second of sound on the default output")
	}
	d, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	const rate = 48000
	tone := make([]int16, rate)
	for i := range tone {
		tone[i] = int16(6000 * math.Sin(2*math.Pi*440*float64(i)/rate))
	}
	pos := d.Write(tone)
	if err := d.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for pos < len(tone) && time.Now().Before(deadline) {
		pos += d.Write(tone[pos:])
		time.Sleep(5 * time.Millisecond)
	}
	for d.Buffered() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	d.Stop()
	if pos != len(tone) {
		t.Errorf("wrote %d of %d samples", pos, len(tone))
	}
	t.Logf("underruns: %d", d.Underruns())
}
