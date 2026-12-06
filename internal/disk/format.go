package disk

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Format is a disk image format that can be created and edited.
type Format int

// Image formats.
const (
	D64 Format = iota + 1 // 1541, 35 or 40 tracks
	D71                   // 1571, 70 tracks, two sides
	D81                   // 1581, 80 tracks of 40 sectors
)

// Tracks of the double sided and the 3.5 inch formats.
const (
	Tracks70 = 70
	Tracks80 = 80
)

// Image sizes in bytes of the other formats (without error bytes).
const (
	SizeD71 = 1366 * 256
	SizeD81 = 3200 * 256
)

func (f Format) String() string {
	switch f {
	case D64:
		return "d64"
	case D71:
		return "d71"
	case D81:
		return "d81"
	}
	return "?"
}

// Ext is the file extension with the dot.
func (f Format) Ext() string { return "." + f.String() }

// FormatForExt maps ".d64", ".D71" and so on (the dot is optional).
func FormatForExt(ext string) (Format, bool) {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "d64":
		return D64, true
	case "d71":
		return D71, true
	case "d81":
		return D81, true
	}
	return 0, false
}

// FormatForPath maps a file name by its extension (any path style).
func FormatForPath(p string) (Format, bool) {
	p = strings.ReplaceAll(p, `\`, "/")
	return FormatForExt(filepath.Ext(p))
}

// DefaultTracks is the track count a new image of the format has.
func (f Format) DefaultTracks() int {
	switch f {
	case D71:
		return Tracks70
	case D81:
		return Tracks80
	}
	return Tracks35
}

// ValidTracks reports whether n is a track count of the format.
func (f Format) ValidTracks(n int) bool {
	switch f {
	case D64:
		return n == Tracks35 || n == Tracks40
	case D71:
		return n == Tracks70
	case D81:
		return n == Tracks80
	}
	return false
}

// detect finds the format, the track count and whether error bytes follow
// the sectors from the size of an image.
func detect(n int) (f Format, tracks int, errInfo, ok bool) {
	switch n {
	case Size35:
		return D64, Tracks35, false, true
	case Size35 + 683:
		return D64, Tracks35, true, true
	case Size40:
		return D64, Tracks40, false, true
	case Size40 + 768:
		return D64, Tracks40, true, true
	case SizeD71:
		return D71, Tracks70, false, true
	case SizeD71 + 1366:
		return D71, Tracks70, true, true
	case SizeD81:
		return D81, Tracks80, false, true
	case SizeD81 + 3200:
		return D81, Tracks80, true, true
	}
	return 0, 0, false, false
}

// geometry knows where the sectors of an image are.
type geometry struct {
	format  Format
	tracks  int
	start   [Tracks80 + 2]int // index of the first sector of each track
	sectors int
}

func newGeometry(f Format, tracks int) *geometry {
	g := &geometry{format: f, tracks: tracks}
	for t := 1; t <= tracks; t++ {
		g.start[t+1] = g.start[t] + g.spt(t)
	}
	g.sectors = g.start[tracks+1]
	return g
}

// spt is the number of sectors of a track, 0 when there is no such track.
func (g *geometry) spt(t int) int {
	if t < 1 || t > g.tracks {
		return 0
	}
	switch g.format {
	case D71:
		return SectorsPerTrack((t-1)%35 + 1)
	case D81:
		return 40
	}
	return SectorsPerTrack(t)
}

func (g *geometry) valid(t, s int) bool { return s >= 0 && s < g.spt(t) }

func (g *geometry) offset(t, s int) int { return (g.start[t] + s) * 256 }

// Errors of the editor.
var (
	ErrReadOnly  = errors.New("the image is read only")
	ErrNoEntry   = errors.New("no such directory entry")
	ErrPartition = errors.New("entries of a partition cannot be changed")
	ErrBadImage  = errors.New("not a disk image")
	ErrDamaged   = errors.New("damaged disk image")
)

func damaged(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrDamaged, fmt.Sprintf(format, a...))
}
