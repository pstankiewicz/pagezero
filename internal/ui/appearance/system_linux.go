//go:build linux

package appearance

import (
	"context"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

const gsettingsTimeout = 300 * time.Millisecond

var (
	gsOnce sync.Once
	// gsState is 0 until gsettings has answered, then 1 (light) or 2 (dark).
	gsState atomic.Int32
)

// Dark reports whether the system look is dark (GNOME: color-scheme). It
// never waits: gsettings runs once in the background, and until it has
// answered (or when it is missing) ok is false; the window asks again when
// it gets the focus.
func Dark() (dark, ok bool) {
	gsOnce.Do(func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), gsettingsTimeout)
			defer cancel()
			out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output()
			if err != nil {
				return
			}
			if d, ok := Parse(string(out)); ok {
				if d {
					gsState.Store(2)
				} else {
					gsState.Store(1)
				}
			}
		}()
	})
	switch gsState.Load() {
	case 1:
		return false, true
	case 2:
		return true, true
	}
	return false, false
}
