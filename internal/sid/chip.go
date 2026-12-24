// Package sid plays Commodore 64 music: it parses PSID and RSID files, runs
// the tune's code on the 6502 core of internal/m6502 inside a small C64
// model, and feeds the SID register writes, with cycle timing, to the reSIDfp
// emulation.
//
// The SID chip itself is the Chip interface. The real implementation is reSIDfp
// (GPL-2.0-or-later, vendored in third_party/libresidfp) behind a thin C
// interface and needs cgo; without cgo NewChip returns ErrNoChip and
// everything else, the parser, the CPU model and the player logic, still
// works with any other Chip, for example the recording one used by the tests.
//
// Nothing in this package opens an audio device or loads anything at startup:
// a chip, a player or a device exists only after the caller asks for one.
package sid

import (
	"errors"
	"fmt"
)

// Model is the SID chip model.
type Model uint8

// SID chip models.
const (
	MOS6581 Model = iota
	CSG8580
)

func (m Model) String() string {
	switch m {
	case MOS6581:
		return "6581"
	case CSG8580:
		return "8580"
	}
	return fmt.Sprintf("Model(%d)", uint8(m))
}

// Resample is the method that turns the 1 MHz chip output into audio samples.
type Resample uint8

// Resampling methods.
const (
	// ResampleSinc is the high quality method (the default).
	ResampleSinc Resample = iota
	// ResampleLinear is fast and of lower quality.
	ResampleLinear
	// ResampleNone makes one sample per CPU cycle (about 1 MHz). It is meant
	// for analysis, not for playback.
	ResampleNone
)

// Clock frequencies of the machine in Hz.
const (
	ClockPAL  = 985248.0
	ClockNTSC = 1022727.0
)

// ErrNoChip is returned by NewChip in a build without cgo.
var ErrNoChip = errors.New("sid: the reSIDfp emulation is not in this build (built without cgo)")

// Chip is one SID chip. Its time moves only through Clock: the caller runs
// the chip to the cycle of a register access, then writes. A Chip is not safe
// for concurrent use.
type Chip interface {
	// SetModel switches between 6581 and 8580 and keeps the register state.
	SetModel(Model) error
	// SetSampling sets the CPU clock in Hz, the method and the output rate
	// in Hz. It must be called before the first Clock; it may be called
	// again later (the built-in emulator does when a reset switches its
	// machine between PAL and NTSC).
	SetSampling(clockHz float64, method Resample, rateHz float64) error
	// Reset resets the chip (the voice mutes stay) and runs it chipSettle
	// cycles with the output dropped, so that it is as on a C64 that has been
	// on for a while (the envelope counters have run down to 0).
	Reset()
	// Write writes register reg (0..31) at the current time.
	Write(reg uint8, v uint8)
	// Read reads like the chip does; write-only registers return the last
	// value written to the bus.
	Read(reg uint8) uint8
	// Peek reads without side effects. Register $1B is OSC3 (the upper 8
	// bits of the oscillator of voice 3) and $1C is ENV3 (its envelope).
	Peek(reg uint8) uint8
	// SetVoiceMute silences voice 0..2 whatever the tune writes. Unmuting
	// restores the last control register value written.
	SetVoiceMute(voice int, mute bool)
	// VoiceMuted reports the mute state of voice 0..2.
	VoiceMuted(voice int) bool
	// EnableFilter turns the analog filter emulation on or off.
	EnableFilter(on bool)
	// SetScope turns the voice tap on or off. While it is on, Clock also
	// records, for every sample it makes, the output of each of the three
	// voices before the filter and the volume (a muted voice is silent).
	// Turning it off drops what was recorded.
	SetScope(on bool) error
	// ScopeTake appends the voice samples recorded since the last call to the
	// three slices and forgets them. There is one sample per audio sample
	// Clock made, the same count for every voice.
	ScopeTake(dst *[3][]int16)
	// Clock runs the chip for the given number of cycles and appends the
	// samples it makes to dst, returning the extended slice.
	Clock(cycles int, dst []int16) ([]int16, error)
	// Close frees the chip. It must be called once; the chip is unusable
	// afterwards.
	Close()
}

// ChipFactory makes a chip of the given model. NewChip is the default one.
type ChipFactory func(Model) (Chip, error)

// MaxClockCycles is the largest number of cycles one Clock call accepts. A
// longer run is the caller's job to split; the limit keeps the sample buffer
// the wrapper reserves small.
const MaxClockCycles = 1 << 22

// chipSettle is how long a chip runs after Reset with its output dropped
// (its digital part only: the oscillators and the envelope generators).
// The envelope counters come up at $AA (reSIDfp, and reSID in VICE) and a
// reset keeps them; in the release of the reset (rate 0, and the reset
// restarts the rate counter) they run down to 0 in at most 756 steps of 9
// cycles (with the exponential divider) from $FF, 6804 cycles
// (TestChipSettle). On a C64 that has been on for a while they are 0: VICE's
// ENV3 reads 0 at the start of a tune, where a fresh chip read $AA and counted
// up from there after a gate (TestVICEOSC3).
// The settle also sets the phase of the rate counters at the start, which
// is random on a C64; the VICE comparisons set it to VICE's cycles since
// its reset (setSettle), so that ENV3 steps at the same cycles.
var chipSettle = 0x2000
