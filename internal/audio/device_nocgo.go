//go:build !cgo

package audio

// Version returns "" in a build without cgo.
func Version() string { return "" }

// Available reports whether a Device can be made (false without cgo).
func Available() bool { return false }

// Device is a stub in a build without cgo; New always fails.
type Device struct{}

// New returns ErrUnavailable.
func New(cfg Config) (*Device, error) {
	if _, err := cfg.withDefaults(); err != nil {
		return nil, err
	}
	return nil, ErrUnavailable
}

// The methods exist so that code using a Device builds without cgo. A Device
// cannot be made there, so none of them runs.

func (d *Device) SampleRate() int           { return 0 }
func (d *Device) Channels() int             { return 0 }
func (d *Device) BufferMs() int             { return 0 }
func (d *Device) Start() error              { return ErrUnavailable }
func (d *Device) Pause()                    {}
func (d *Device) Stop()                     {}
func (d *Device) Close()                    {}
func (d *Device) Write(s []int16) int       { return 0 }
func (d *Device) Free() int                 { return 0 }
func (d *Device) Buffered() int             { return 0 }
func (d *Device) Clear()                    {}
func (d *Device) Underruns() int            { return 0 }
func (d *Device) Running() bool             { return false }
func (d *Device) readForTest(o []int16) int { return 0 }
