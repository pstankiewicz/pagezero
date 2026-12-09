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

// SetSound turns the sound of a running emulator on or off (the resource
// Sound).
func SetSound(ctx context.Context, c *binmon.Client, on bool) error {
	v := 0
	if on {
		v = 1
	}
	return c.SetResourceInt(ctx, "Sound", v)
}
