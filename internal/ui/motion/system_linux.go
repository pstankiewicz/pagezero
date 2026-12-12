//go:build linux

package motion

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// gsettingsTimeout is how long the one run of gsettings may take.
const gsettingsTimeout = 300 * time.Millisecond

var (
	gsOnce sync.Once
	// gsState is 0 until gsettings has answered, then 1 (animations on) or
	// 2 (animations off).
	gsState atomic.Int32
)

// startGSettings asks GNOME once, in the background, so the start of the
// program never waits for it. A missing program, a failure or a timeout
// leave the state unknown.
func startGSettings() {
	gsOnce.Do(func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), gsettingsTimeout)
			defer cancel()
			out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "enable-animations").Output()
			if err != nil {
				return
			}
			if on, ok := parseGSettingsBool(string(out)); ok {
				if on {
					gsState.Store(1)
				} else {
					gsState.Store(2)
				}
			}
		}()
	})
}

// SystemReduced reports whether the system asks for less motion (GNOME:
// enable-animations is off; otherwise gtk-enable-animations in GTK's
// settings.ini). It never waits: until gsettings has answered, only the
// settings files count.
func SystemReduced() bool {
	startGSettings()
	switch gsState.Load() {
	case 1:
		return false
	case 2:
		return true
	}
	return gtkIniReduced()
}

// gtkIniReduced reads the GTK 3 and 4 settings files.
func gtkIniReduced() bool {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" || !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		dir = filepath.Join(home, ".config")
	}
	for _, v := range []string{"gtk-4.0", "gtk-3.0"} {
		data, err := readCapped(filepath.Join(dir, v, "settings.ini"))
		if err != nil {
			continue
		}
		if on, ok := iniAnimations(data); ok {
			return !on
		}
	}
	return false
}

// readCapped reads at most maxSettingLen+1 bytes of a file.
func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, maxSettingLen+1)
	n, _ := f.Read(buf)
	return buf[:n], nil
}
