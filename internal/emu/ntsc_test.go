package emu

import (
	"math"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/debugger"
	"pagezero/internal/sid"
	"pagezero/internal/vicii"
)

// The built-in machine on NTSC: the picture, the pace, the SID clock and the
// debugger follow the 6567R8.

func TestFrameDurationOf(t *testing.T) {
	if d := FrameDurationOf(vicii.TimingFor(vicii.PAL)); d != FrameDuration {
		t.Fatalf("PAL frame %v, want %v", d, FrameDuration)
	}
	d := FrameDurationOf(vicii.TimingFor(vicii.NTSC))
	if hz := float64(time.Second) / float64(d); math.Abs(hz-59.826) > 0.001 {
		t.Fatalf("NTSC frame %v: %.4f Hz", d, hz)
	}
}

// fakeSID makes the session's chip the fake and gives it back.
func fakeSID(t *testing.T) *fakeChip {
	chip := &fakeChip{}
	old := newReSID
	newReSID = func(sid.Model) (sid.Chip, error) { return chip, nil }
	t.Cleanup(func() { newReSID = old })
	return chip
}

func TestSessionNTSC(t *testing.T) {
	chip := fakeSID(t)
	var redraws atomic.Int32
	s, err := NewSession(Config{ROMs: synthROMs(t), Standard: vicii.NTSC, Sound: true,
		NewOutput: func() (Output, error) { return &fakeOut{}, nil },
		OnFrame:   func() { redraws.Add(1) }}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !s.NTSC() || s.Lines() != 263 {
		t.Fatalf("NTSC %v, %d lines", s.NTSC(), s.Lines())
	}
	if got := chip.clockHz.Load(); got != int64(sid.ClockNTSC) {
		t.Fatalf("SID clock %d Hz", got)
	}
	start := time.Now()
	time.Sleep(500 * time.Millisecond)
	n := s.Frames()
	el := time.Since(start)
	want := float64(el) / float64(FrameDurationOf(vicii.TimingFor(vicii.NTSC)))
	low := want * 0.8
	if raceOn {
		low = 1
	}
	if float64(n) < low || float64(n) > want*1.1+2 {
		t.Fatalf("%d frames in %v, want about %.0f (59.8 Hz)", n, el, want)
	}
	if w, h := s.Size(); w != Width || h != NTSCHeight {
		t.Fatalf("frame %dx%d", w, h)
	}
	// Cycles clocked on the SID match the NTSC frames.
	waitFor(t, "a few frames", 2*time.Second, func() bool { return s.Frames() > n+2 })
	s.SetPaused(true)
	waitFor(t, "the pause", 2*time.Second, func() bool { return redraws.Load() == int32(s.Frames()) })
	frames := int64(s.Frames())
	if c := chip.clocks.Load(); c < (frames-1)*17095 || c > (frames+1)*17095 {
		t.Fatalf("SID clocked %d cycles in %d frames", c, frames)
	}
}

// SetStandard waits for the next reset: the program running is not
// disturbed, the reset brings the NTSC chip, its frame size and SID clock.
func TestSessionSetStandardAtReset(t *testing.T) {
	chip := fakeSID(t)
	s, err := NewSession(Config{ROMs: synthROMs(t), Sound: true,
		NewOutput: func() (Output, error) { return &fakeOut{}, nil }}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	waitFor(t, "frames", 2*time.Second, func() bool { return s.Frames() > 2 })
	s.SetStandard(vicii.NTSC)
	f0 := s.Frames()
	waitFor(t, "more frames", 2*time.Second, func() bool { return s.Frames() > f0+2 })
	if s.NTSC() || chip.clockHz.Load() != int64(sid.ClockPAL) {
		t.Fatal("the standard changed before a reset")
	}
	if _, h := s.Size(); h != Height {
		t.Fatalf("PAL frame height %d", h)
	}
	s.Reset()
	waitFor(t, "the NTSC machine", 2*time.Second, func() bool {
		_, h := s.Size()
		return s.NTSC() && h == NTSCHeight
	})
	if chip.clockHz.Load() != int64(sid.ClockNTSC) {
		t.Fatalf("SID clock %d after the switch", chip.clockHz.Load())
	}
	px := make([]byte, Width*Height)
	for i := range px {
		px[i] = 0xEE
	}
	s.Frame(px)
	if px[Width*NTSCHeight-1] == 0xEE || px[Width*NTSCHeight] != 0xEE {
		t.Fatal("Frame did not copy exactly the NTSC picture")
	}
	s.SetStandard(vicii.PAL)
	s.Reset()
	waitFor(t, "back to PAL", 2*time.Second, func() bool {
		_, h := s.Size()
		return !s.NTSC() && h == Height
	})
}

// Run to Raster Line takes the NTSC lines (0 to 262) and the frame step is an
// NTSC frame of cycles.
func TestBuiltinNTSCRasterStop(t *testing.T) {
	_, d := debugSetupStd(t, vicii.NTSC, DebugOptions{})
	ctx := ctxT(t)
	if err := d.RunToRaster(ctx, 263); err == nil {
		t.Fatal("line 263 accepted on NTSC")
	}
	if err := d.RunToRaster(ctx, 262); err != nil {
		t.Fatal(err)
	}
	st := waitStop(t, d, debugger.ReasonRaster)
	if st.Registers.Raster != 262 {
		t.Fatalf("stopped on line %d", st.Registers.Raster)
	}
	if err := d.RunToRaster(ctx, 262); err != nil {
		t.Fatal(err)
	}
	st = waitStop(t, d, debugger.ReasonRaster)
	frame := uint64(vicii.TimingFor(vicii.NTSC).CyclesPerFrame())
	if st.Registers.Raster != 262 || st.CyclesSince+7 < frame || st.CyclesSince > frame+7 {
		t.Fatalf("one frame later: line %d, %d cycles, want about %d", st.Registers.Raster, st.CyclesSince, frame)
	}
}

// The NTSC frame loop allocates nothing either.
func TestNTSCFrameLoopAllocFree(t *testing.T) {
	_, d := debugSetupStd(t, vicii.NTSC, DebugOptions{})
	ctx := ctxT(t)
	var allocs float64
	var lines int
	err := d.call(ctx, func(m *c64emu.Machine) {
		d.h.letGo(goal{})
		d.s.held.Store(true)
		lines = m.Timing().Lines
		allocs = testing.AllocsPerRun(20, func() { m.RunFrame() })
	})
	if err != nil {
		t.Fatal(err)
	}
	if lines != 263 || allocs != 0 {
		t.Fatalf("%d lines, %v allocations per frame", lines, allocs)
	}
}

// reSIDfp takes the NTSC clock, also after it ran on the PAL one (a reset
// that switches the standard), and makes the samples of the NTSC frame.
func TestRealChipNTSCClock(t *testing.T) {
	if !sid.Available() {
		t.Skip("no cgo: no reSIDfp")
	}
	c, err := sid.NewChip(sid.MOS6581)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	a := newSound(c, 0)
	if err := c.SetSampling(sid.ClockPAL, sid.ResampleSinc, SampleRate); err != nil {
		t.Fatal(err)
	}
	a.Sync(c64emu.CyclesPerFrame)
	if n := len(a.take()); n < 950 || n > 970 {
		t.Fatalf("%d samples in a PAL frame", n)
	}
	a.SetStandard(vicii.TimingFor(vicii.NTSC))
	a.Reset()
	if a.err != nil {
		t.Fatal(a.err)
	}
	const frames = 10
	a.Sync(c64emu.CyclesPerFrame + frames*17095)
	// 17095 cycles at 1022727 Hz are 802.3 samples at 48 kHz.
	if n := len(a.take()); n < frames*802-20 || n > frames*803+20 {
		t.Fatalf("%d samples in %d NTSC frames", n, frames)
	}
}
