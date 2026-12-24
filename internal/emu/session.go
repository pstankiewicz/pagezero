package emu

import (
	"errors"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/audio"
	"pagezero/internal/c64emu"
	"pagezero/internal/sid"
	"pagezero/internal/vicii"
)

// FrameDuration is one PAL frame: 19656 cycles at 985248 Hz (50.125 Hz).
const FrameDuration = time.Duration(int64(c64emu.CyclesPerFrame) * int64(time.Second) / c64emu.ClockHz)

// FrameDurationOf is one frame of a standard: FrameDuration for PAL, 17095
// cycles at 1022727 Hz (59.826 Hz) for NTSC.
func FrameDurationOf(t vicii.Timing) time.Duration {
	return time.Duration(int64(t.CyclesPerFrame()) * int64(time.Second) / int64(t.ClockHz))
}

// maxLagFrames is how many frames the pacing may fall behind before it gives
// up catching up (a slow machine or a stall) and starts again from now.
const maxLagFrames = 5

// Output is where the sound goes: mono samples at SampleRate.
// internal/audio.Device is one; the tests use a fake.
type Output interface {
	Write(samples []int16) int
	Buffered() int
	Clear()
	Start() error
	Stop()
	Close()
}

// Sound buffering: the output starts once startSamples wait in it, and
// samples beyond maxSamples are dropped (the wall clock and the sound card's
// clock drift apart a little; dropping keeps the delay bounded).
const (
	startSamples = 2 * SampleRate / 50 // 40 ms
	maxSamples   = 4 * SampleRate / 50 // 80 ms
)

// Config of a session.
type Config struct {
	// ROMs are the KERNAL, BASIC and character ROM images (required).
	ROMs *c64emu.ROMSet
	// Sound turns the SID on. Without it, or without cgo, the SID's
	// registers still work but nothing is heard.
	Sound bool
	// SIDModel is the chip model of the default SID (the zero value is the
	// 6581). NewChip, when set, makes the chip instead.
	SIDModel sid.Model
	// NewChip makes the SID; nil means reSIDfp (sid.NewChip of SIDModel).
	NewChip func() (sid.Chip, error)
	// NewOutput makes the sound output; nil means the system's device.
	NewOutput func() (Output, error)
	// OnFrame is called on the session's goroutine after each frame is
	// published (the UI asks for a redraw there). It must not block.
	OnFrame func()
	// Standard is the VIC-II the machine starts with: vicii.PAL (the zero
	// value) or vicii.NTSC. Session.SetStandard changes it at a reset.
	Standard vicii.Variant
}

// ErrClosed is returned by the methods of a closed session.
var ErrClosed = errors.New("emu: the session is closed")

// Session runs a machine on its own goroutine. Its methods are safe for
// concurrent use; the machine itself is only touched by the goroutine, so
// the input and the commands are queued and applied between frames.
type Session struct {
	m     *c64emu.Machine
	vid   *video
	snd   *sound
	out   Output
	onFr  func()
	sndOn bool // the output was started

	mu     sync.Mutex
	queue  []func(*c64emu.Machine)
	spare  []func(*c64emu.Machine) // the other queue, reused
	bufs   [2][]byte
	bufH   [2]int // the rows of the picture in each buffer
	front  int    // the buffer the UI reads
	seq    uint64 // frames published
	closed bool

	taps tapper // goroutine only: typed chords (see taps.go)

	wake chan struct{} // cap 1: a command is queued or the state changed
	quit chan struct{}
	done chan struct{}

	paused  atomic.Bool
	warp    atomic.Bool
	viewAt  atomic.Int64 // unix nanoseconds: the UI last took a picture, or warp was switched on
	viewTTL atomic.Int64 // nanoseconds without a picture taken after which warp is paced
	jammed  atomic.Bool
	ntsc    atomic.Bool // the machine has an NTSC VIC-II now
	frames  atomic.Uint64
	soundEr atomic.Pointer[error]

	imgErr   atomic.Pointer[error] // the last write-back of the disk image failed with this
	imgSaves atomic.Uint64         // successful write-backs of the disk image

	resetDone bool      // goroutine only: a Reset ran and no frame was published since
	lastDraw  time.Time // goroutine only: the last OnFrame call in warp

	// held: a debugger holds the CPU (see debug.go); the machine does not
	// run, like paused, but the user's pause is a separate flag. onHalt is
	// called on the goroutine when a hook of the machine stopped a frame or
	// the CPU jammed; it is set and cleared on the goroutine only.
	held   atomic.Bool
	onHalt func(r c64emu.StopReason)
	// onReset is called on the goroutine after a Reset while a debugger is
	// attached, so it sees the reset (set and cleared on the goroutine).
	onReset func()
}

// Errors of writing a SAVE back to a mounted disk image file (see
// Session.ImageError); test with errors.Is.
var (
	// ErrImageReadOnly: the image file cannot be written.
	ErrImageReadOnly = c64emu.ErrImageReadOnly
	// ErrImageGone: the image file was moved or deleted.
	ErrImageGone = c64emu.ErrImageGone
	// ErrImageWrite: any other failure writing the image file.
	ErrImageWrite = c64emu.ErrImageWrite
)

// ImageSaves is the number of times a SAVE was written back to the mounted
// disk image file (mounted with Drive.MountImageFile). The UI can show "saved
// to the disk image" when it grows.
func (s *Session) ImageSaves() uint64 { return s.imgSaves.Load() }

// ImageError is why the last SAVE to the mounted disk image file was not
// written (ErrImageReadOnly, ErrImageGone or ErrImageWrite, wrapped), or nil
// when the last write-back worked or none happened. BASIC got an error for
// that SAVE; nothing was lost, the image is as it was.
func (s *Session) ImageError() error {
	if p := s.imgErr.Load(); p != nil {
		return *p
	}
	return nil
}

func (s *Session) imageWritten(_ string, err error) {
	if err != nil {
		s.imgErr.Store(&err)
		return
	}
	s.imgErr.Store(nil)
	s.imgSaves.Add(1)
}

// NewSession makes the machine and starts its goroutine, paused when paused
// is true. The caller must Close it.
func NewSession(cfg Config, paused bool) (*Session, error) {
	s := &Session{
		vid:  newVideo(cfg.Standard),
		onFr: cfg.OnFrame,
		wake: make(chan struct{}, 1),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	mc := c64emu.Config{ROMs: cfg.ROMs, Video: s.vid, Standard: cfg.Standard}
	if cfg.Sound {
		if chip, out, err := openSound(cfg); err == nil {
			s.out = out
			s.snd = newSound(chip, 0)
			mc.Audio = s.snd
		} else {
			s.setSoundErr(err)
		}
	}
	m, err := c64emu.New(mc)
	if err != nil {
		s.closeSound()
		return nil, err
	}
	s.m = m
	m.Drive().OnImageWrite = s.imageWritten
	if s.snd != nil {
		s.snd.last = m.Cycles()
	}
	s.bufs[0] = make([]byte, Width*Height)
	s.bufs[1] = make([]byte, Width*Height)
	_, h := s.vid.r.Size()
	s.bufH = [2]int{h, h}
	s.ntsc.Store(m.Timing().Variant == vicii.NTSC)
	s.paused.Store(paused)
	go s.loop()
	return s, nil
}

// newReSID makes the default chip; tests replace it to see the model.
var newReSID = sid.NewChip

// SetSIDModel switches the chip to a 6581 or an 8580 between two frames; the
// registers and the sound that is playing carry on. It does nothing without
// a chip.
func (s *Session) SetSIDModel(m sid.Model) {
	s.Do(func(*c64emu.Machine) {
		if s.snd != nil {
			if err := s.snd.chip.SetModel(m); err != nil && s.SoundErr() == nil {
				s.setSoundErr(err)
			}
		}
	})
}

// SetStandard chooses the VIC-II (vicii.PAL or vicii.NTSC) of the machine. It
// takes effect at the next reset (Reset, a Run or a debug start resets the
// machine), like swapping a real C64 for another: the program that runs now
// goes on undisturbed. The picture size (Size), the frame rate and the SID's
// clock follow it.
func (s *Session) SetStandard(v vicii.Variant) {
	s.Do(func(m *c64emu.Machine) { m.SetStandard(v) })
}

// NTSC reports whether the machine has an NTSC VIC-II now.
func (s *Session) NTSC() bool { return s.ntsc.Load() }

// Lines is the number of raster lines of the machine's frame now: 312 on
// PAL, 263 on NTSC.
func (s *Session) Lines() int {
	if s.NTSC() {
		return vicii.TimingFor(vicii.NTSC).Lines
	}
	return c64emu.LinesPerFrame
}

func openSound(cfg Config) (sid.Chip, Output, error) {
	newChip := cfg.NewChip
	if newChip == nil {
		newChip = func() (sid.Chip, error) { return newReSID(cfg.SIDModel) }
	}
	chip, err := newChip()
	if err != nil {
		return nil, nil, err
	}
	if err := chip.SetSampling(sidClock(cfg.Standard), sid.ResampleSinc, SampleRate); err != nil {
		chip.Close()
		return nil, nil, err
	}
	chip.Reset()
	newOut := cfg.NewOutput
	if newOut == nil {
		newOut = func() (Output, error) {
			d, err := audio.New(audio.Config{SampleRate: SampleRate, Channels: 1})
			if err != nil {
				return nil, err
			}
			return d, nil
		}
	}
	out, err := newOut()
	if err != nil {
		chip.Close()
		return nil, nil, err
	}
	return chip, out, nil
}

func (s *Session) setSoundErr(err error) { s.soundEr.Store(&err) }

// SoundErr is why there is no sound (no cgo, no output device), or nil.
func (s *Session) SoundErr() error {
	if p := s.soundEr.Load(); p != nil {
		return *p
	}
	return nil
}

func (s *Session) closeSound() {
	if s.out != nil {
		s.out.Close()
		s.out = nil
	}
	if s.snd != nil {
		s.snd.chip.Close()
		s.snd = nil
	}
}

// Close stops the goroutine, waits for it and frees the machine, the chip
// and the output. It is safe to call more than once.
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		<-s.done
		return
	}
	s.closed = true
	s.mu.Unlock()
	close(s.quit)
	<-s.done
	s.closeSound()
}

// Done is closed when the session's goroutine has ended (Close).
func (s *Session) Done() <-chan struct{} { return s.done }

// Do queues f to run on the machine between frames; it never blocks. It
// reports false when the session is closed.
func (s *Session) Do(f func(*c64emu.Machine)) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	s.queue = append(s.queue, f)
	s.mu.Unlock()
	s.poke()
	return true
}

// poke wakes the goroutine without blocking.
func (s *Session) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SetPaused pauses or resumes the machine.
func (s *Session) SetPaused(p bool) {
	if s.paused.Swap(p) != p {
		s.poke()
	}
}

// Paused reports whether the machine is paused (by the user or by a JAM).
func (s *Session) Paused() bool { return s.paused.Load() }

// Held reports whether an attached debugger holds the machine (it stopped at
// a breakpoint, a step or a pause of the debugger). The debugger's Continue
// lets it go; SetPaused does not.
func (s *Session) Held() bool { return s.held.Load() }

// SetWarp runs the machine as fast as it goes (no pacing, no sound).
//
// Warp runs without sleeping, so it only does so while the picture is being
// looked at: when the UI has not taken a frame for viewStale (the window is
// minimised or hidden), the machine runs at the pace of a real one and the
// core is free (audit 59, R59-R2). Taking a frame makes it fast again.
func (s *Session) SetWarp(w bool) {
	s.touchView()
	if s.warp.Swap(w) != w {
		s.poke()
	}
}

// viewStale is how long the UI may go without taking a picture before warp
// stops running flat out.
const viewStale = 500 * time.Millisecond

func (s *Session) touchView() { s.viewAt.Store(time.Now().UnixNano()) }

// fast reports whether the machine may run without pacing: warp is on and
// the picture is being taken.
func (s *Session) fast() bool {
	if !s.warp.Load() {
		return false
	}
	ttl := s.viewTTL.Load()
	if ttl == 0 {
		ttl = int64(viewStale)
	}
	return time.Now().UnixNano()-s.viewAt.Load() < ttl
}

// Warp reports whether warp is on.
func (s *Session) Warp() bool { return s.warp.Load() }

// Jammed reports whether the CPU hit a JAM opcode; the session is paused
// then and only Reset helps.
func (s *Session) Jammed() bool { return s.jammed.Load() }

// Frames is the number of frames run.
func (s *Session) Frames() uint64 { return s.frames.Load() }

// Reset is a hard reset; a jammed machine runs again. The characters still
// queued for typing are dropped. An attached debugger sees the reset: a held
// machine stays held and its stop is at the reset vector.
func (s *Session) Reset() {
	s.Do(func(*c64emu.Machine) { s.resetMachine() })
}

// resetMachine is Reset on the goroutine.
func (s *Session) resetMachine() {
	s.m.Reset()
	s.taps.reset()
	s.resetDone = true
	if s.jammed.Swap(false) {
		s.paused.Store(false) // the JAM paused it, not the user
	}
	if s.onReset != nil {
		s.onReset()
	}
}

// Key presses or releases a key of the matrix (see c64emu.Machine.SetKey).
func (s *Session) Key(row, col int, down bool) {
	s.Do(func(m *c64emu.Machine) { m.SetKey(row, col, down) })
}

// ReleaseKeys releases every key and both joysticks (the view lost the
// keyboard).
func (s *Session) ReleaseKeys() {
	s.Do(func(m *c64emu.Machine) {
		m.ReleaseKeys()
		s.taps.reset()
		m.SetJoystick(1, 0)
		m.SetJoystick(2, 0)
	})
}

// Joystick sets joystick port 1 or 2 (c64emu.Joy* bits).
func (s *Session) Joystick(port int, bits byte) {
	s.Do(func(m *c64emu.Machine) { m.SetJoystick(port, bits) })
}

// Restore presses RESTORE.
func (s *Session) Restore() { s.Do(func(m *c64emu.Machine) { m.Restore() }) }

// Size is the size in pixels of the newest frame: Width by Height on PAL,
// Width by NTSCHeight on NTSC.
func (s *Session) Size() (w, h int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Width, s.bufH[s.front]
}

// Frame copies the newest frame as palette indices into dst (Size: Width
// times the height, row-major) and returns its number; 0 means no frame yet.
func (s *Session) Frame(dst []byte) uint64 {
	s.touchView()
	s.mu.Lock()
	defer s.mu.Unlock()
	copy(dst, s.bufs[s.front][:Width*s.bufH[s.front]])
	return s.seq
}

// FrameRGBA draws the newest frame into dst when it is not the one numbered
// have; it returns the frame's number. dst should have the frame's Size; rows
// beyond either height are left as they are, and a dst narrower than Width
// gets nothing.
func (s *Session) FrameRGBA(dst *image.RGBA, have uint64) uint64 {
	s.touchView()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seq == have {
		return have
	}
	src := s.bufs[s.front]
	if dst.Rect.Dx() < Width {
		return s.seq
	}
	rows := min(s.bufH[s.front], dst.Rect.Dy())
	for y := 0; y < rows; y++ {
		row := dst.Pix[y*dst.Stride : y*dst.Stride+Width*4]
		line := src[y*Width : (y+1)*Width]
		for x, c := range line {
			copy(row[x*4:x*4+4], palette[c&15][:])
		}
	}
	return s.seq
}

// FrameSeq is the number of the newest frame.
func (s *Session) FrameSeq() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seq
}

// drain runs the queued commands.
func (s *Session) drain() {
	s.mu.Lock()
	q := s.queue
	s.queue = s.spare[:0]
	s.mu.Unlock()
	for i, f := range q {
		f(s.m)
		q[i] = nil
	}
	if len(q) > 0 {
		s.ntsc.Store(s.m.Timing().Variant == vicii.NTSC) // a reset may have switched it
	}
	s.mu.Lock()
	s.spare = q[:0]
	s.mu.Unlock()
}

// publish makes the renderer's picture the front buffer.
func (s *Session) publish() {
	back := 1 - s.front // only this goroutine changes front
	fr := s.vid.r.Frame()
	copy(s.bufs[back], fr)
	s.mu.Lock()
	s.bufH[back] = len(fr) / Width
	s.front = back
	s.seq++
	s.mu.Unlock()
	s.frames.Add(1)
	if s.onFr == nil {
		return
	}
	if s.warp.Load() {
		// Warp makes hundreds of frames a second: ask for a redraw at the
		// pace of the display only.
		now := time.Now()
		if now.Sub(s.lastDraw) < FrameDuration {
			return
		}
		s.lastDraw = now
	}
	s.onFr()
}

// feedSound sends the frame's samples to the output.
func (s *Session) feedSound() {
	if s.snd == nil {
		return
	}
	b := s.snd.take()
	if s.snd.err != nil && s.SoundErr() == nil {
		s.setSoundErr(s.snd.err)
	}
	if s.out == nil || s.warp.Load() {
		return
	}
	if s.out.Buffered()+len(b) > maxSamples {
		return // ahead of the sound card: drop a frame of sound
	}
	s.out.Write(b)
	if !s.sndOn && s.out.Buffered() >= startSamples {
		if err := s.out.Start(); err != nil {
			s.setSoundErr(err)
			s.out.Close()
			s.out = nil // the chip goes on, unheard
			return
		}
		s.sndOn = true
	}
}

// stopSound closes the output while the machine does not run in real time.
func (s *Session) stopSound() {
	if s.out != nil && s.sndOn {
		s.out.Stop()
		s.out.Clear()
		s.sndOn = false
	}
}

func (s *Session) loop() {
	defer close(s.done)
	defer s.stopSound()
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	next := time.Now()
	for {
		s.drain()
		select {
		case <-s.quit:
			return
		default:
		}
		if s.resetDone {
			s.resetDone = false
			if s.paused.Load() && s.onHalt == nil {
				// A Reset while paused: run one frame so the picture is the
				// reset machine's and not the one from before. Not under the
				// debugger: its hooks must see every instruction it runs.
				s.m.RunFrame()
				if s.snd != nil {
					s.snd.take()
				}
				s.publish()
			}
		}
		if s.paused.Load() || s.held.Load() {
			s.stopSound()
			select {
			case <-s.quit:
				return
			case <-s.wake:
			}
			next = time.Now()
			continue
		}
		if s.snd != nil {
			s.snd.skip = s.warp.Load() // warp does not clock the chip
		}
		s.stepTaps()
		switch r := s.m.RunFrame(); r {
		case c64emu.StopJam:
			s.jammed.Store(true)
			if s.onHalt != nil {
				// The debugger holds the CPU and says why; Reset lets it go.
				s.held.Store(true)
				s.onHalt(r)
			} else {
				s.paused.Store(true)
			}
		case c64emu.StopExec, c64emu.StopAccess:
			// A hook of the debugger stopped the frame: the picture so far
			// is shown and the rest of the frame runs when it lets go.
			s.held.Store(true)
			if s.onHalt != nil {
				s.onHalt(r)
			}
			s.publish()
			s.stopSound()
			continue
		default:
			s.jammed.Store(false) // the CPU runs: a JAM seen before is over
		}
		s.publish()
		s.feedSound()
		if s.warp.Load() {
			s.stopSound()
			if s.fast() {
				next = time.Now()
				continue
			}
			// Warp with nobody looking: keep the pace of a real machine
			// but stay silent.
		}
		d := FrameDurationOf(s.m.Timing())
		next = next.Add(d)
		now := time.Now()
		if now.Sub(next) > maxLagFrames*d {
			next = now
		}
		if !s.sleepUntil(timer, next) {
			return
		}
	}
}

// sleepUntil waits for the deadline, running queued commands meanwhile. It
// returns early when the session is paused or warped, and false when it
// must quit.
func (s *Session) sleepUntil(timer *time.Timer, at time.Time) bool {
	for {
		d := time.Until(at)
		if d <= 0 {
			return true
		}
		timer.Reset(d)
		select {
		case <-s.quit:
			timer.Stop()
			return false
		case <-timer.C:
			return true
		case <-s.wake:
			timer.Stop()
			s.drain()
			if s.paused.Load() || s.held.Load() || s.fast() {
				return true
			}
		}
	}
}
