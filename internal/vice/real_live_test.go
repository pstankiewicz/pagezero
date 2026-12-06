package vice

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"pagezero/internal/vice/binmon"
)

// TestRealLiveReadCost is the prototype measurement of the spec's open
// question "Live while the program runs": how long does VICE stall when the
// IDE reads 1 KB or 64 KB of memory, 10 or 25 times a second, while a program
// runs? It reports two things for every case:
//
//   - the latency of one read as the IDE sees it (mean, 95th percentile, max);
//
//   - the emulated progress lost: a program counts loop iterations in a 24-bit
//     counter in $FB-$FD, and the rate of the counter with the reads is
//     compared with the rate without them.
//
//     PAGEZERO_VICE_TESTS=1 go test ./internal/vice/ -run RealLiveReadCost -v
//
// It only measures; nothing is asserted but that the reads work. One read
// holds at most 65535 bytes (the length of the answer is 16 bits), so "64 KB"
// is 65535 bytes.
func TestRealLiveReadCost(t *testing.T) {
	cfg := realConfig(t)
	dir := t.TempDir()
	prg := filepath.Join(dir, "count.prg")
	// SYS 2061 at $0801, then: loop inc $fb / bne / inc $fc / bne / inc $fd / jmp loop.
	code := []byte{
		0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x9E, 0x32, 0x30, 0x36, 0x31, 0x00, 0x00, 0x00,
		0xE6, 0xFB, 0xD0, 0xFC, 0xE6, 0xFC, 0xD0, 0xF8, 0xE6, 0xFD, 0x4C, 0x0D, 0x08,
	}
	if err := os.WriteFile(prg, code, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Launch(context.Background(), cfg, Program{Path: prg})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	c := s.Client()

	counter := func() uint32 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		b, err := c.MemoryGet(ctx, binmon.MemoryRange{Start: 0xFB, End: 0xFD})
		_ = c.Resume(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
	}
	// Wait for the program to start counting.
	deadline := time.Now().Add(60 * time.Second)
	for counter() == 0 || counter() == counter() {
		if time.Now().After(deadline) {
			t.Fatal("the counting program did not start")
		}
		time.Sleep(200 * time.Millisecond)
	}

	// rate runs for d, reading size bytes perSec times a second (0: none),
	// and returns counts per second and the latency of every read.
	rate := func(size, perSec int, d time.Duration) (float64, []time.Duration) {
		var lat []time.Duration
		start := counter()
		t0 := time.Now()
		if perSec > 0 {
			tick := time.NewTicker(time.Second / time.Duration(perSec))
			defer tick.Stop()
			for time.Since(t0) < d {
				<-tick.C
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				r0 := time.Now()
				first := uint16(0x0400)
				if size == 0xFFFF {
					first = 0
				}
				b, err := c.MemoryGet(ctx, binmon.MemoryRange{Start: first, End: first + uint16(size-1)})
				_ = c.Resume(ctx) // a command stops the CPU in the monitor; it runs again after this
				lat = append(lat, time.Since(r0))
				cancel()
				if err != nil || len(b) != size {
					t.Fatalf("read of %d bytes: %v (%d bytes)", size, err, len(b))
				}
			}
		} else {
			time.Sleep(d)
		}
		end := counter()
		wall := time.Since(t0)
		delta := (end - start) & 0xFFFFFF
		return float64(delta) / wall.Seconds(), lat
	}

	const phase = 4 * time.Second
	base1, _ := rate(0, 0, phase)
	base2, _ := rate(0, 0, phase)
	base := (base1 + base2) / 2
	t.Logf("baseline: %.0f loops/s (two runs: %.0f, %.0f)", base, base1, base2)
	for _, size := range []int{1024, 0xFFFF} {
		for _, perSec := range []int{10, 25} {
			r, lat := rate(size, perSec, phase)
			sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
			var sum time.Duration
			for _, l := range lat {
				sum += l
			}
			mean := sum / time.Duration(len(lat))
			p95 := lat[len(lat)*95/100]
			t.Logf("%6d bytes x %2d/s: mean %v p95 %v max %v; emulation %.1f%% of baseline (lost %.1f%%); reads busy %.1f%% of the time",
				size, perSec, mean.Round(10*time.Microsecond), p95.Round(10*time.Microsecond), lat[len(lat)-1].Round(10*time.Microsecond),
				100*r/base, 100*(1-r/base), 100*sum.Seconds()/phase.Seconds())
		}
	}
	fmt.Println()
}
