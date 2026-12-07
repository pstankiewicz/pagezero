package audio

import "testing"

func TestConfigDefaultsAndValidation(t *testing.T) {
	c, err := Config{}.withDefaults()
	if err != nil || c.SampleRate != 48000 || c.Channels != 1 || c.BufferMs != 30 || c.RingFrames != 8192 {
		t.Errorf("defaults: %+v %v", c, err)
	}
	bad := []Config{
		{SampleRate: 100},
		{SampleRate: 1000000},
		{Channels: 3},
		{BufferMs: 5},
		{BufferMs: 1000},
		{RingFrames: 1000},
		{RingFrames: 64},
		{Backend: 9},
	}
	for _, b := range bad {
		if _, err := b.withDefaults(); err == nil {
			t.Errorf("%+v accepted", b)
		}
		if _, err := New(b); err == nil {
			t.Errorf("New(%+v) accepted", b)
		}
	}
}

func TestNewWithoutCgoFails(t *testing.T) {
	if Available() {
		t.Skip("cgo build")
	}
	if _, err := New(Config{}); err != ErrUnavailable {
		t.Errorf("%v", err)
	}
}
