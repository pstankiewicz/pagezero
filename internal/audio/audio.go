// Package audio plays 16-bit PCM through the system's audio output with
// miniaudio (vendored in third_party/miniaudio) behind a thin C layer.
//
// A Device is a ring buffer and an output device that pulls from it on its
// own thread. The pull side is C only: it never calls into Go, so a garbage
// collection pause cannot stall it, and the Go side only has to keep the ring
// a few tens of milliseconds ahead. Making a Device touches no hardware;
// the output opens at Start and closes at Stop, so nothing runs on the audio
// side while nothing plays. Tests must use BackendNull, which has a real
// callback thread but no hardware.
//
// Without cgo, New returns ErrUnavailable.
package audio

import (
	"errors"
	"fmt"
)

// Backend selects the output.
type Backend uint8

const (
	// BackendAuto is the system's output: Core Audio, WASAPI, PulseAudio or
	// ALSA.
	BackendAuto Backend = iota
	// BackendNull has no hardware: the callback thread runs and drains the
	// ring at the pace of real time. For tests.
	BackendNull
)

// Config describes a Device.
type Config struct {
	Backend Backend
	// SampleRate in Hz; 0 means 48000.
	SampleRate int
	// Channels is 1 or 2; 0 means 1.
	Channels int
	// BufferMs is the size of the device's own buffer in milliseconds;
	// 0 means 30. The whole delay is this plus what the writer keeps in the
	// ring: keep the sum within 20 to 40 ms.
	BufferMs int
	// RingFrames is the size of the ring in frames, a power of two; 0 means
	// 8192 (170 ms at 48 kHz).
	RingFrames int
}

// Defaults of Config.
const (
	DefaultSampleRate = 48000
	DefaultBufferMs   = 30
	DefaultRingFrames = 8192
)

// ErrUnavailable is returned by New in a build without cgo.
var ErrUnavailable = errors.New("audio: not available in this build (built without cgo)")

func (c Config) withDefaults() (Config, error) {
	if c.SampleRate == 0 {
		c.SampleRate = DefaultSampleRate
	}
	if c.Channels == 0 {
		c.Channels = 1
	}
	if c.BufferMs == 0 {
		c.BufferMs = DefaultBufferMs
	}
	if c.RingFrames == 0 {
		c.RingFrames = DefaultRingFrames
	}
	switch {
	case c.SampleRate < 8000 || c.SampleRate > 192000:
		return c, fmt.Errorf("audio: sample rate %d Hz is outside 8000..192000", c.SampleRate)
	case c.Channels < 1 || c.Channels > 2:
		return c, fmt.Errorf("audio: %d channels (1 or 2)", c.Channels)
	case c.BufferMs < 10 || c.BufferMs > 300:
		return c, fmt.Errorf("audio: buffer of %d ms is outside 10..300", c.BufferMs)
	case c.RingFrames < 256 || c.RingFrames > 1<<20 || c.RingFrames&(c.RingFrames-1) != 0:
		return c, fmt.Errorf("audio: ring of %d frames is not a power of two in 256..1048576", c.RingFrames)
	case c.Backend != BackendAuto && c.Backend != BackendNull:
		return c, fmt.Errorf("audio: unknown backend %d", c.Backend)
	}
	return c, nil
}
