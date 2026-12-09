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
