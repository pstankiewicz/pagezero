package ide

import (
	"context"
	"errors"
	"time"

	"pagezero/internal/vice"
)

// setWarp turns the warp mode of a running emulator on or off (the fast boot
// of a guest language, see Emulator.FastGuestBoot).
func setWarp(ctx context.Context, s Session, on bool) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	return vice.SetWarp(ctx, c, on)
}

// ErrDrive8Unsupported: the emulator of the session is not a VICE with a
// monitor connection (the built-in emulator has no switchable drive).
var ErrDrive8Unsupported = errors.New("ide: this emulator has no drive 8 to switch")

// setDrive8 switches drive 8 of a running VICE off or on.
func setDrive8(ctx context.Context, s Session, off bool) error {
	c, err := monitorOf(s)
	if err != nil {
		return ErrDrive8Unsupported
	}
	return vice.SetDrive8(ctx, c, off)
}

// waitSettled waits until the screen of the emulator stops changing, at most
// max.
func waitSettled(ctx context.Context, s Session, max time.Duration) error {
	t, ok := s.(interface {
		WaitSettled(ctx context.Context, max time.Duration) error
	})
	if !ok {
		return errors.New("ide: the emulator session cannot wait for the screen")
	}
	return t.WaitSettled(ctx, max)
}

// volumeOf reads the sound volume of a running emulator.
func volumeOf(ctx context.Context, s Session) (int, error) {
	c, err := monitorOf(s)
	if err != nil {
		return 0, err
	}
	return vice.Volume(ctx, c)
}

// setVolume sets the sound volume of a running emulator.
func setVolume(ctx context.Context, s Session, v int) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	return vice.SetVolume(ctx, c, v)
}
