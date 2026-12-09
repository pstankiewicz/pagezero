package vice

import (
	"context"
	"fmt"

	"pagezero/internal/vice/binmon"
)

// ReadGeometry reads the position and size of the emulator window from its
// resources (Window0Xpos, Window0Ypos, Window0Width, Window0Height). An
// emulator without a window, or a size that is not plausible, gives an error.
func ReadGeometry(ctx context.Context, c *binmon.Client) (Geometry, error) {
	var v [4]int
	for i, name := range [...]string{"Window0Xpos", "Window0Ypos", "Window0Width", "Window0Height"} {
		n, err := c.ResourceInt(ctx, name)
		if err != nil {
			return Geometry{}, err
		}
		v[i] = n
	}
	g := Geometry{X: v[0], Y: v[1], W: v[2], H: v[3]}
	if !g.Valid() {
		return Geometry{}, fmt.Errorf("vice: window geometry %+v is not plausible", g)
	}
	return g, nil
}

// FastSpeed is the speed limit, in percent, of the fast boot of a guest
// language (see Config.Warp and SetWarp).
const FastSpeed = 10000

// SetWarp lets a running emulator run as fast as the host allows (on: the
// speed limit FastSpeed) or sets the limit back to 100 % (off), through the
// resource Speed. VICE 3.10 has no resource for its warp mode (WarpMode does
// not exist) and refuses Speed 0 (measured).
func SetWarp(ctx context.Context, c *binmon.Client, on bool) error {
	v := 100
	if on {
		v = FastSpeed
	}
	return c.SetResourceInt(ctx, "Speed", v)
}

// Speed reads the speed limit of a running emulator in percent (0: none).
func Speed(ctx context.Context, c *binmon.Client) (int, error) { return c.ResourceInt(ctx, "Speed") }

// Volume reads the sound volume of a running emulator (0..100).
func Volume(ctx context.Context, c *binmon.Client) (int, error) {
	return c.ResourceInt(ctx, "SoundVolume")
}

// SetVolume sets the sound volume of a running emulator. The fast boot of a
// guest language mutes with it, not with the Sound resource: VICE 3.10 with
// Sound 0 and a speed limit of 10000 percent hung in about one run in four
// (measured), with the volume at 0 it did not.
func SetVolume(ctx context.Context, c *binmon.Client, v int) error {
	return c.SetResourceInt(ctx, "SoundVolume", v)
}

// SetSound turns the sound of a running emulator on or off (the resource
// Sound).
func SetSound(ctx context.Context, c *binmon.Client, on bool) error {
	v := 0
	if on {
		v = 1
	}
	return c.SetResourceInt(ctx, "Sound", v)
}
