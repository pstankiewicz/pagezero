package emu

import (
	"bytes"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/disk"
	"pagezero/internal/sid"
)

// synthROMs is a synthetic ROM set (no real ROM data): the KERNAL loops at
// $E000, its interrupt vectors point at RTI.
func synthROMs(t testing.TB) *c64emu.ROMSet {
	t.Helper()
	k := bytes.Repeat([]byte{0xEA}, c64emu.KernalSize)
	put := func(addr uint16, code ...byte) { copy(k[addr-0xE000:], code) }
	put(0xE000, 0x4C, 0x00, 0xE0) // JMP $E000
	put(0xE100, 0x40)             // RTI
	put(0xFFFA, 0x00, 0xE1, 0x00, 0xE0, 0x00, 0xE1)
	set, err := c64emu.NewROMSet(k, bytes.Repeat([]byte{0xBA}, c64emu.BasicSize), bytes.Repeat([]byte{0x00}, c64emu.ChargenSize))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// realROMs reads the ROMs of the local VICE installation; it skips without
// one. PageZero never ships ROMs.
func realROMs(t testing.TB) *c64emu.ROMSet {
	t.Helper()
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("no VICE installation (x64sc) on the PATH")
	}
	set, err := c64emu.LoadROMs(c64emu.ROMSource{ViceExe: exe})
	if err != nil {
		t.Skip("the ROMs of the VICE installation were not found:", err)
	}
	return set
}

// fakeOut is a sound output that counts what it gets.
type fakeOut struct {
	mu                    sync.Mutex
	got, buffered         int
	starts, stops, closes int
}

func (f *fakeOut) Write(b []int16) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got += len(b)
	f.buffered = 2 * len(b) // the card has played the rest
	return len(b)
}

func (f *fakeOut) Buffered() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.buffered
}
func (f *fakeOut) Clear()       {}
func (f *fakeOut) Start() error { f.mu.Lock(); f.starts++; f.mu.Unlock(); return nil }
func (f *fakeOut) Stop()        { f.mu.Lock(); f.stops++; f.mu.Unlock() }
func (f *fakeOut) Close()       { f.mu.Lock(); f.closes++; f.mu.Unlock() }

// fakeChip is a SID that makes one sample per 20 cycles and records writes.
type fakeChip struct {
	sid.Chip // unused methods panic
	writes   atomic.Int32
	resets   atomic.Int32
	clocks   atomic.Int64 // cycles clocked
	closed   atomic.Bool
	model    atomic.Int32 // the last SetModel plus 1
	clockHz  atomic.Int64 // the last SetSampling clock
}

func (c *fakeChip) SetSampling(hz float64, _ sid.Resample, _ float64) error {
	c.clockHz.Store(int64(hz))
	return nil
}
func (c *fakeChip) Reset()               { c.resets.Add(1) }
func (c *fakeChip) Write(reg, v uint8)   { c.writes.Add(1) }
func (c *fakeChip) Read(reg uint8) uint8 { return 0x42 }
func (c *fakeChip) Clock(n int, dst []int16) ([]int16, error) {
	c.clocks.Add(int64(n))
	for i := 0; i < n/20; i++ {
		dst = append(dst, 1)
	}
	return dst, nil
}
func (c *fakeChip) Close() { c.closed.Store(true) }
func (c *fakeChip) SetModel(m sid.Model) error {
	c.model.Store(int32(m) + 1)
	return nil
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for !cond() {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSessionPacingPauseWarp(t *testing.T) {
	var redraws atomic.Int32
	s, err := NewSession(Config{ROMs: synthROMs(t), OnFrame: func() { redraws.Add(1) }}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	time.Sleep(60 * time.Millisecond)
	if s.Frames() != 0 {
		t.Fatalf("a paused session ran %d frames", s.Frames())
	}
	s.SetPaused(false)
	start := time.Now()
	time.Sleep(500 * time.Millisecond)
	n := s.Frames()
	el := time.Since(start)
	want := float64(el) / float64(FrameDuration)
	low := want * 0.8
	if raceOn {
		low = 1 // the race detector makes a frame slower than real time
	}
	if float64(n) < low || float64(n) > want*1.1+2 {
		t.Fatalf("%d frames in %v, want about %.0f", n, el, want)
	}
	if int(redraws.Load()) != int(n) || s.FrameSeq() != n {
		t.Fatalf("redraws %d, seq %d, frames %d", redraws.Load(), s.FrameSeq(), n)
	}
	s.SetPaused(true)
	// A frame in flight finishes after SetPaused (slowly under the race
	// detector or load); once the count has not moved for two polls no
	// frame can start any more.
	prev, stable := s.Frames(), 0
	waitFor(t, "the frames to stop", 10*time.Second, func() bool {
		time.Sleep(50 * time.Millisecond)
		if n := s.Frames(); n != prev {
			prev, stable = n, 0
		} else {
			stable++
		}
		return stable >= 2
	})
	a := s.Frames()
	time.Sleep(100 * time.Millisecond)
	if b := s.Frames(); b != a {
		t.Fatalf("paused but %d frames ran", b-a)
	}
	s.SetWarp(true)
	s.SetPaused(false)
	time.Sleep(200 * time.Millisecond)
	if w := s.Frames() - a; w < 40 && !raceOn {
		t.Fatalf("warp ran only %d frames in 200 ms", w)
	}
}

// Warp runs flat out only while the UI takes pictures; with nobody looking
// (minimised window) it keeps the pace of a real machine (audit 59, R59-R2).
func TestSessionWarpPacedWhenNobodyLooks(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.viewTTL.Store(int64(30 * time.Millisecond))
	s.SetWarp(true)
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	// Looking: fast.
	a, seq := s.Frames(), uint64(0)
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		seq = s.FrameRGBA(img, seq)
	}
	fast := s.Frames() - a
	if !raceOn && fast < 30 {
		t.Fatalf("warp with a viewer ran only %d frames in 300 ms", fast)
	}
	// Not looking: the first stale frames may run, then the pace is 50 a second.
	time.Sleep(100 * time.Millisecond)
	a = s.Frames()
	time.Sleep(600 * time.Millisecond)
	slow := s.Frames() - a
	want := float64(600*time.Millisecond) / float64(FrameDuration)
	if float64(slow) > want*1.3+2 {
		t.Fatalf("warp with nobody looking ran %d frames in 600 ms, want about %.0f", slow, want)
	}
	if !s.Warp() {
		t.Fatal("warp was switched off")
	}
	// Looking again: fast again.
	a = s.Frames()
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		seq = s.FrameRGBA(img, seq)
	}
	if again := s.Frames() - a; !raceOn && again < 30 {
		t.Fatalf("warp did not speed up when looked at again: %d frames", again)
	}
}

func TestSessionCommandsAndFrame(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Border red, background green, display on.
	s.Do(func(m *c64emu.Machine) {
		m.Poke(0xD020, 2)
		m.Poke(0xD021, 5)
		m.Poke(0xD011, 0x1B)
		m.Poke(0xD018, 0x14) // the character ROM (all zero here) at $1000
	})
	seq := s.FrameSeq()
	waitFor(t, "two frames", 2*time.Second, func() bool { return s.FrameSeq() >= seq+2 })
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	if got := s.FrameRGBA(img, 0); got == 0 {
		t.Fatal("no frame")
	}
	if c := img.RGBAAt(0, 0); [4]byte{c.R, c.G, c.B, c.A} != palette[2] {
		t.Fatalf("border pixel %v", c)
	}
	if c := img.RGBAAt(Width/2, Height/2); [4]byte{c.R, c.G, c.B, c.A} != palette[5] {
		t.Fatalf("background pixel %v", c)
	}
	idx := make([]byte, Width*Height)
	s.Frame(idx)
	if idx[0] != 2 || idx[Height/2*Width+Width/2] != 5 {
		t.Fatalf("indices %d %d", idx[0], idx[Height/2*Width+Width/2])
	}
	// The same frame is not drawn twice.
	have := s.FrameSeq()
	s.SetPaused(true)
	time.Sleep(50 * time.Millisecond)
	have = s.FrameSeq()
	if s.FrameRGBA(img, have) != have {
		t.Fatal("frame number changed while paused")
	}
}

func TestSessionSoundFeeding(t *testing.T) {
	out := &fakeOut{}
	chip := &fakeChip{}
	s, err := NewSession(Config{ROMs: synthROMs(t), Sound: true,
		NewChip:   func() (sid.Chip, error) { return chip, nil },
		NewOutput: func() (Output, error) { return out, nil }}, false)
	if err != nil {
		t.Fatal(err)
	}
	s.Do(func(m *c64emu.Machine) { m.Poke(0xD418, 15) })
	waitFor(t, "sound", 2*time.Second, func() bool {
		out.mu.Lock()
		defer out.mu.Unlock()
		return out.starts > 0 && out.got > 5000
	})
	if chip.writes.Load() == 0 {
		t.Fatal("no SID write reached the chip")
	}
	s.SetPaused(true)
	waitFor(t, "stop on pause", time.Second, func() bool {
		out.mu.Lock()
		defer out.mu.Unlock()
		return out.stops > 0
	})
	s.Close()
	s.Close()
	if out.closes != 1 || !chip.closed.Load() {
		t.Fatalf("closes %d, chip closed %v", out.closes, chip.closed.Load())
	}
	if s.Do(func(*c64emu.Machine) {}) {
		t.Fatal("a closed session took a command")
	}
}

// TestSessionSoak starts and stops sessions and checks that the goroutines
// and the heap return to where they were.
func TestSessionSoak(t *testing.T) {
	roms := synthROMs(t)
	measure := func() (int, uint64) {
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return runtime.NumGoroutine(), ms.HeapAlloc
	}
	// One round first, so that lazily made runtime state is in the baseline.
	cycle := func(i int) {
		s, err := NewSession(Config{ROMs: roms, Sound: true,
			NewChip:   func() (sid.Chip, error) { return &fakeChip{}, nil },
			NewOutput: func() (Output, error) { return &fakeOut{}, nil }}, i%2 == 0)
		if err != nil {
			t.Fatal(err)
		}
		s.SetPaused(false)
		s.Key(1, 2, true)
		s.SetWarp(i%3 == 0)
		waitFor(t, "a frame", 2*time.Second, func() bool { return s.Frames() > 0 })
		s.SetPaused(true)
		s.Close()
	}
	cycle(0)
	g0, h0 := measure()
	for i := 0; i < 40; i++ {
		cycle(i)
	}
	g1, h1 := measure()
	if g1 > g0 {
		t.Fatalf("goroutines %d after, %d before", g1, g0)
	}
	if h1 > h0+512<<10 {
		t.Fatalf("heap grew from %d to %d bytes", h0, h1)
	}
	t.Logf("goroutines %d/%d, heap %d -> %d", g0, g1, h0, h1)
}

func TestSessionNeedsROMs(t *testing.T) {
	g := runtime.NumGoroutine()
	if _, err := NewSession(Config{}, false); err == nil {
		t.Fatal("no ROMs accepted")
	}
	if runtime.NumGoroutine() > g {
		t.Fatal("a failed session left a goroutine")
	}
}

func TestSessionJamPausesAndResetResumes(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Do(func(m *c64emu.Machine) {
		m.Poke(0x1000, 0x02) // JAM
		r := m.Registers()
		r.PC = 0x1000
		m.SetRegisters(r)
	})
	waitFor(t, "jam", 2*time.Second, s.Jammed)
	if !s.Paused() {
		t.Fatal("a jammed session is not paused")
	}
	s.Reset()
	waitFor(t, "reset", 2*time.Second, func() bool { return !s.Jammed() && !s.Paused() })
	n := s.Frames()
	waitFor(t, "running again", 2*time.Second, func() bool { return s.Frames() > n+2 })
}

// E56-B3: a JAM is over when the machine runs again by any route (the UI
// resets through Do and SetPaused, not Session.Reset).
func TestSessionJamClearedWhenRunning(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Do(func(m *c64emu.Machine) {
		m.Poke(0x1000, 0x02)
		r := m.Registers()
		r.PC = 0x1000
		m.SetRegisters(r)
	})
	waitFor(t, "jam", 2*time.Second, s.Jammed)
	s.Do(func(m *c64emu.Machine) { m.Reset() })
	s.SetPaused(false)
	waitFor(t, "jam flag cleared", 2*time.Second, func() bool { return !s.Jammed() && !s.Paused() })
	n := s.Frames()
	waitFor(t, "running", 2*time.Second, func() bool { return s.Frames() > n+2 && !s.Jammed() })
}

// E56-P5: Reset resets the SID chip.
func TestSessionResetResetsChip(t *testing.T) {
	chip := &fakeChip{}
	s, err := NewSession(Config{ROMs: synthROMs(t), Sound: true,
		NewChip:   func() (sid.Chip, error) { return chip, nil },
		NewOutput: func() (Output, error) { return &fakeOut{}, nil }}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	before := chip.resets.Load()
	s.Reset()
	waitFor(t, "chip reset", 2*time.Second, func() bool { return chip.resets.Load() > before })
}

// E56-R3: warp does not clock the SID, and writes still reach it.
func TestSessionWarpDoesNotClockChip(t *testing.T) {
	chip := &fakeChip{}
	s, err := NewSession(Config{ROMs: synthROMs(t), Sound: true,
		NewChip:   func() (sid.Chip, error) { return chip, nil },
		NewOutput: func() (Output, error) { return &fakeOut{}, nil }}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetWarp(true)
	s.SetPaused(false)
	s.Do(func(m *c64emu.Machine) { m.Poke(0xD418, 15) })
	waitFor(t, "warp frames", 5*time.Second, func() bool { return s.Frames() > 20 })
	if c := chip.clocks.Load(); c != 0 {
		t.Fatalf("the chip was clocked %d cycles in warp", c)
	}
	if chip.writes.Load() == 0 {
		t.Fatal("a register write did not reach the chip in warp")
	}
	s.SetWarp(false)
	waitFor(t, "clocking after warp", 5*time.Second, func() bool { return chip.clocks.Load() > 0 })
}

// E56-R6: a Reset while paused shows the reset machine, not the old picture.
func TestSessionResetWhilePausedPublishesFrame(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Reset()
	waitFor(t, "a frame after Reset", 2*time.Second, func() bool { return s.FrameSeq() >= 1 })
	if !s.Paused() {
		t.Fatal("the session should stay paused")
	}
	n := s.Frames()
	time.Sleep(100 * time.Millisecond)
	if s.Frames() != n || n != 1 {
		t.Fatalf("frames %d then %d, want exactly one", n, s.Frames())
	}
}

// E56-B5: the session reports the write-back of a SAVE to a mounted image.
func TestSessionImageWriteBack(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	im, err := disk.Create(disk.D64, disk.Options{Name: "t", ID: "ab"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "t.d64")
	if err := os.WriteFile(path, im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	s.Do(func(m *c64emu.Machine) {
		_ = m.Drive().MountImageFile(path, im.Bytes())
		m.Drive().OnImageWrite(path, nil) // as the drive calls it
		close(done)
	})
	<-done
	if s.ImageSaves() != 1 || s.ImageError() != nil {
		t.Fatalf("saves %d err %v", s.ImageSaves(), s.ImageError())
	}
	s.Do(func(m *c64emu.Machine) { m.Drive().OnImageWrite(path, c64emu.ErrImageGone) })
	waitFor(t, "image error", 2*time.Second, func() bool { return errors.Is(s.ImageError(), ErrImageGone) })
}

// The model of the settings reaches reSIDfp: when the session makes the chip
// and when it is switched.
func TestSessionSIDModel(t *testing.T) {
	var made atomic.Int32
	chip := &fakeChip{}
	old := newReSID
	newReSID = func(m sid.Model) (sid.Chip, error) {
		made.Store(int32(m) + 1)
		return chip, nil
	}
	defer func() { newReSID = old }()
	s, err := NewSession(Config{ROMs: synthROMs(t), Sound: true, SIDModel: sid.CSG8580,
		NewOutput: func() (Output, error) { return &fakeOut{}, nil }}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := made.Load(); got != int32(sid.CSG8580)+1 {
		t.Fatalf("chip made as model %d", got-1)
	}
	s.SetSIDModel(sid.MOS6581)
	waitFor(t, "the switch", 2*time.Second, func() bool { return chip.model.Load() == int32(sid.MOS6581)+1 })
}

// With cgo the real chip takes both models and keeps its registers.
func TestRealChipModels(t *testing.T) {
	if !sid.Available() {
		t.Skip("no cgo: no reSIDfp")
	}
	for _, m := range []sid.Model{sid.MOS6581, sid.CSG8580} {
		c, err := sid.NewChip(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SetModel(sid.CSG8580 + sid.MOS6581 - m); err != nil {
			t.Errorf("%v: %v", m, err)
		}
		c.Close()
	}
}
