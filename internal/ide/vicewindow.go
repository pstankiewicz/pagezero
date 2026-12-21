package ide

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"pagezero/internal/fsutil"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// This file remembers where the emulator window was, per machine, in a file
// of PageZero's own (vice-window.json next to settings.toml). It is never
// VICE's own configuration file: the window is handed to VICE with command
// line options at each start.

const (
	maxWindowFile  = 64 << 10
	maxWindowKeys  = 16
	windowPollTime = 5 * time.Second
)

// WindowPath is where vice-window.json is.
func (c *UserConfig) WindowPath() string {
	if c == nil {
		return ""
	}
	return filepath.Join(c.Dir, "vice-window.json")
}

type windowFile struct {
	Version int                      `json:"version"`
	Windows map[string]vice.Geometry `json:"windows"`
}

// windowMu serialises the read-modify-write of the file inside the process.
var windowMu sync.Mutex

func readWindows(path string) windowFile {
	f := windowFile{Version: 1, Windows: map[string]vice.Geometry{}}
	fh, err := fsutil.OpenRegular(path)
	if err != nil {
		return f
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, maxWindowFile+1))
	if err != nil || len(data) > maxWindowFile {
		return f
	}
	var got windowFile
	if json.Unmarshal(data, &got) != nil {
		return f
	}
	for k, g := range got.Windows {
		if len(f.Windows) < maxWindowKeys && g.Valid() {
			f.Windows[k] = g
		}
	}
	return f
}

// LoadWindow returns the remembered window of a machine ("c64"), or the zero
// Geometry when none is known or the file is not usable.
func LoadWindow(path, machine string) vice.Geometry {
	if path == "" {
		return vice.Geometry{}
	}
	windowMu.Lock()
	defer windowMu.Unlock()
	return readWindows(path).Windows[machine]
}

// SaveWindow remembers the window of a machine. A geometry that is not
// plausible is dropped.
func SaveWindow(path, machine string, g vice.Geometry) error {
	if path == "" || machine == "" || !g.Valid() {
		return nil
	}
	windowMu.Lock()
	defer windowMu.Unlock()
	f := readWindows(path)
	if f.Windows[machine] == g {
		return nil
	}
	if _, ok := f.Windows[machine]; !ok && len(f.Windows) >= maxWindowKeys {
		return errors.New("ide: too many remembered windows")
	}
	f.Windows[machine] = g
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(f); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vice-window-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(buf.Bytes())
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

// readWindow reads the window of a running emulator through its monitor.
func readWindow(ctx context.Context, s Session) (vice.Geometry, error) {
	c, err := monitorOf(s)
	if err != nil {
		return vice.Geometry{}, err
	}
	return vice.ReadGeometry(ctx, c)
}

// setSound turns the sound of a running emulator on or off.
func setSound(ctx context.Context, s Session, on bool) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	return vice.SetSound(ctx, c, on)
}

// resumeMachine lets the emulation run again: every monitor command stops
// the CPU until it is resumed (measured with VICE 3.10: without it the
// machine stands still after a resource read).
func resumeMachine(ctx context.Context, s Session) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	return c.Resume(ctx)
}

// resetMachine soft-resets the running emulator.
func resetMachine(ctx context.Context, s Session) error {
	c, err := monitorOf(s)
	if err != nil {
		return err
	}
	return c.Reset(ctx, binmon.ResetSoft)
}
