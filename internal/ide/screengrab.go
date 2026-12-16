package ide

import (
	"context"
	"errors"

	"pagezero/internal/vice/binmon"
)

// ErrNoScreen means the debug session cannot grab the screen (a session of
// an emulator other than VICE).
var ErrNoScreen = errors.New("ide: the session cannot grab the screen")

// screenGrabber is what a session offers to read the VIC's picture;
// *debugger.Session does.
type screenGrabber interface {
	Screen(ctx context.Context) (binmon.Display, error)
}

// CanGrabScreen reports that the session can grab the screen.
func (d *Debug) CanGrabScreen() bool {
	_, ok := d.sess.(screenGrabber)
	return ok
}

// GrabScreen reads the screen as palette indices. It halts the machine for
// the time of the read, which the caller must not do from the UI goroutine;
// the animated capture calls it from a goroutine of its own.
func (d *Debug) GrabScreen(ctx context.Context) (binmon.Display, error) {
	g, ok := d.sess.(screenGrabber)
	if !ok {
		return binmon.Display{}, ErrNoScreen
	}
	return g.Screen(ctx)
}
