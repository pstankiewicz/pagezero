// Package emu runs the built-in C64 emulator for the IDE: it joins the
// machine core (internal/c64emu) with the VIC-II renderer (internal/vicii)
// and the reSIDfp SID (internal/sid) and runs the machine on a goroutine of
// its own, paced to the frame rate of its video standard (PAL or NTSC), with
// the sound going to internal/audio. See docs/emulator.md.
//
// Nothing exists before NewSession: no goroutine, no timer, no ROM read, no
// audio device. A paused session's goroutine blocks on a channel; it uses no
// CPU and holds no timer.
package emu

import (
	"pagezero/internal/c64emu"
	"pagezero/internal/sid"
	"pagezero/internal/vicii"
)

// Frame size in pixels: the visible area VICE shows by default. Height is the
// PAL height, the tallest frame; an NTSC frame has NTSCHeight rows (see
// Session.Size).
const (
	Width      = vicii.FrameWidth
	Height     = vicii.PALHeight
	NTSCHeight = vicii.NTSCHeight
)

// video adapts the renderer to the machine's Video interface.
type video struct {
	r   *vicii.Renderer
	rs  [2]*vicii.Renderer // the renderer of each standard, made when first used
	bus vicii.VideoBus     // the machine's bus, converted once
}

func newVideo(v vicii.Variant) *video {
	vd := &video{}
	vd.use(v)
	return vd
}

// use makes the renderer of a standard the current one.
func (v *video) use(std vicii.Variant) {
	i := 0
	if std == vicii.NTSC {
		i = 1
	}
	if v.rs[i] == nil {
		v.rs[i] = vicii.NewRenderer(std)
	}
	v.r = v.rs[i]
	v.r.Reset()
}

// SetStandard follows a machine Reset that switched the VIC-II.
func (v *video) SetStandard(t vicii.Timing) { v.use(t.Variant) }

func (v *video) Step(c vicii.Cycle, regs *[0x40]byte, bus c64emu.VideoBus) {
	if v.bus == nil {
		v.bus = bus // the same value every cycle: no conversion per cycle
	}
	v.r.Step(c, regs, v.bus)
}

func (v *video) Collisions() (spriteSprite, spriteBackground byte) { return v.r.Collisions() }

// SampleRate is the rate of the sound in Hz (mono).
const SampleRate = 48000

// sound adapts a SID chip to the machine's Audio interface: the chip is run
// up to the cycle of every register access and to the end of each frame,
// and the samples it makes collect in buf until the session takes them.
type sound struct {
	chip sid.Chip
	last uint64 // the cycle the chip has run to
	buf  []int16
	err  error // the first error of the chip
	skip bool  // warp: the chip is not clocked (register writes still reach it)
}

// SetStandard follows a machine Reset that switched the VIC-II: the chip is
// clocked at the new processor clock (the machine resets it next).
func (a *sound) SetStandard(t vicii.Timing) {
	if err := a.chip.SetSampling(float64(t.ClockHz), sid.ResampleSinc, SampleRate); err != nil && a.err == nil {
		a.err = err
	}
}

// sidClock is the processor clock of a standard for the SID.
func sidClock(v vicii.Variant) float64 {
	if v == vicii.NTSC {
		return sid.ClockNTSC
	}
	return sid.ClockPAL
}

func newSound(chip sid.Chip, start uint64) *sound {
	// One PAL frame is 960 samples at 48 kHz; room for a few.
	return &sound{chip: chip, last: start, buf: make([]int16, 0, 4096)}
}

func (a *sound) clockTo(cycle uint64) {
	if cycle <= a.last {
		return
	}
	n := cycle - a.last
	a.last = cycle
	if a.skip {
		return
	}
	for n > 0 {
		step := min(n, uint64(sid.MaxClockCycles))
		var err error
		a.buf, err = a.chip.Clock(int(step), a.buf)
		if err != nil && a.err == nil {
			a.err = err
		}
		n -= step
	}
}

func (a *sound) Write(cycle uint64, reg, v byte) {
	a.clockTo(cycle)
	a.chip.Write(reg&31, v)
}

func (a *sound) Read(cycle uint64, reg byte) byte {
	a.clockTo(cycle)
	return a.chip.Read(reg & 31)
}

func (a *sound) Sync(cycle uint64) { a.clockTo(cycle) }

// Reset puts the chip in its power-on state: no voice keeps a gate, an
// envelope or the filter from the program that ran before.
func (a *sound) Reset() { a.chip.Reset() }

// take returns the samples made since the last call; the slice is reused.
func (a *sound) take() []int16 {
	b := a.buf
	a.buf = a.buf[:0]
	return b
}

// palette is the RGBA of the 16 colours.
var palette = func() (p [16][4]byte) {
	for i, c := range vicii.Palette() {
		p[i] = [4]byte{c.R, c.G, c.B, 0xFF}
	}
	return p
}()
