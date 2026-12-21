package basicload

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"pagezero/internal/disk"
	"pagezero/internal/fsutil"
)

// maxLoaderFile bounds the file read for a loader: a .d64 with 40 tracks and
// error bytes is 197376 bytes; a PRG is under 64 KiB.
const maxLoaderFile = 256 << 10

// IsLoader reports whether a dialect image is a loader that VICE autostarts
// (a .prg, or a .d64 whose first program is the loader) rather than a
// cartridge.
func IsLoader(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".prg", ".d64":
		return true
	}
	return false
}

// ReadLoader returns the loader PRG (load address and program) that VICE
// autostarts from the image: the file itself for a .prg, the first program of
// the directory for a .d64 (what the autostart of a disk loads).
func ReadLoader(path string) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxLoaderFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxLoaderFile {
		return nil, fmt.Errorf("basicload: %s is larger than %d bytes", filepath.Base(path), maxLoaderFile)
	}
	if _, ok := disk.FormatForPath(path); !ok {
		return data, nil
	}
	d, err := disk.Read(data)
	if err != nil {
		return nil, fmt.Errorf("basicload: %s: %w", filepath.Base(path), err)
	}
	for _, e := range d.Entries {
		if e.Type == disk.PRG && e.Closed {
			return e.Data, nil
		}
	}
	return nil, fmt.Errorf("basicload: %s has no program file", filepath.Base(path))
}
