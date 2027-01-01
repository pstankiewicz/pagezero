package vice

import (
	"context"
	"errors"

	"pagezero/internal/vice/binmon"
)

// Errors of SetDrive8.
var (
	// ErrNoDrive8: the emulator runs without drive 8 (drive8type 0).
	ErrNoDrive8 = errors.New("vice: drive 8 is not there (drive8 \"none\")")
	// ErrDrive8Off and ErrDrive8On: the drive is in the state asked for.
	ErrDrive8Off = errors.New("vice: drive 8 is already off")
	ErrDrive8On  = errors.New("vice: drive 8 is already on")
)

// SetDrive8 switches drive 8 of a running emulator off (off) or back on,
// through the resource Drive8TrueEmulation: off, the IEC bus has no device
// 8 (a KERNAL LOAD ends with DEVICE NOT PRESENT) and the disk image stays
// attached; on, the drive answers again with the same disk. Measured with
// VICE 3.10: Drive8Type 0 and back detaches the disk (the program would
// find an empty drive), and the resources IECDevice8 and VirtualDevice8 do
// not exist. The drive type is never changed, so there is nothing to
// remember. ErrNoDrive8 when the run has no drive 8; ErrDrive8Off and
// ErrDrive8On when it is already in the state asked for (a drive that runs
// without true drive emulation counts as off).
func SetDrive8(ctx context.Context, c *binmon.Client, off bool) error {
	t, err := c.ResourceInt(ctx, "Drive8Type")
	if err != nil {
		return err
	}
	if t == 0 {
		return ErrNoDrive8
	}
	te, err := c.ResourceInt(ctx, "Drive8TrueEmulation")
	if err != nil {
		return err
	}
	switch {
	case off && te == 0:
		return ErrDrive8Off
	case !off && te != 0:
		return ErrDrive8On
	}
	v := 1
	if off {
		v = 0
	}
	return c.SetResourceInt(ctx, "Drive8TrueEmulation", v)
}
