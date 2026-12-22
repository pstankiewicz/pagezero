//go:build darwin || linux || freebsd

package emu

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"pagezero/internal/c64emu"
)

func cpuTime(t *testing.T) time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatal(err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// TestSessionCPU measures the CPU a session takes at 100 % speed: the booted
// BASIC with the SID (reSIDfp when built with cgo) and the renderer, the
// sound going to a fake output. Opt in (PAGEZERO_EMU_CPU=1); it reports the
// share of one core.
func TestSessionCPU(t *testing.T) {
	if os.Getenv("PAGEZERO_EMU_CPU") != "1" {
		t.Skip("set PAGEZERO_EMU_CPU=1 to measure")
	}
	roms := realROMs(t)
	heap := func() uint64 {
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}
	h0 := heap()
	s, err := NewSession(Config{ROMs: roms, Sound: true, NewOutput: func() (Output, error) { return &fakeOut{}, nil }}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SoundErr(); err != nil {
		t.Log("no SID:", err)
	}
	s.SetWarp(true)
	waitFor(t, "boot", 20*time.Second, func() bool { return s.Frames() > 150 })
	s.SetWarp(false)
	s.Do(func(m *c64emu.Machine) { m.Type("10 POKE 53280,PEEK(53266):GOTO 10\nRUN\n") })
	time.Sleep(time.Second)
	t.Logf("Go heap of a running session: %d KB", (heap()-h0)>>10)
	c0, w0, f0 := cpuTime(t), time.Now(), s.Frames()
	time.Sleep(3 * time.Second)
	c1, w1, f1 := cpuTime(t), time.Now(), s.Frames()
	share := float64(c1-c0) / float64(w1.Sub(w0)) * 100
	t.Logf("100 %% speed: %.1f %% of one core, %d frames in %v (%.2f fps)", share, f1-f0, w1.Sub(w0), float64(f1-f0)/w1.Sub(w0).Seconds())
	// Warp: how fast it goes.
	s.SetWarp(true)
	c0, w0, f0 = cpuTime(t), time.Now(), s.Frames()
	time.Sleep(2 * time.Second)
	c1, w1, f1 = cpuTime(t), time.Now(), s.Frames()
	t.Logf("warp: %.0f fps (%.0f %% speed), %.0f %% of one core", float64(f1-f0)/w1.Sub(w0).Seconds(),
		float64(f1-f0)/w1.Sub(w0).Seconds()/50.125*100, float64(c1-c0)/float64(w1.Sub(w0))*100)
	// Paused: nothing.
	s.SetPaused(true)
	time.Sleep(100 * time.Millisecond)
	c0, w0 = cpuTime(t), time.Now()
	time.Sleep(time.Second)
	c1, w1 = cpuTime(t), time.Now()
	t.Logf("paused: %.2f %% of one core", float64(c1-c0)/float64(w1.Sub(w0))*100)
}
