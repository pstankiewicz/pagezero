// Package music is the music side of a project: what a .sid file asks of the
// program that includes it (the memory it occupies, its init and play
// routines), the source lines that include it for each assembler, the code
// that calls it from a raster interrupt, the check against the other
// segments of the memory map, and the external programs around it (sidreloc
// and the trackers).
//
// Nothing here runs by itself. The programs are started only by an explicit
// command of the user and only from the paths in the user's settings; a
// project file names a tune or a song file and a tracker by its ID, never a
// program.
package music

import (
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"pagezero/internal/fsutil"
	"pagezero/internal/memmap"
	"pagezero/internal/sid"
)

// MaxFile bounds a tune that is read.
const MaxFile = sid.MaxFileSize

// Info is what a program needs to know about a tune to include it.
type Info struct {
	Name     string // base name of the file
	Format   string // "PSID" or "RSID"
	Title    string
	Author   string
	Released string

	// Load and End are the memory the tune occupies: [Load, End).
	Load, End uint32
	Init      uint16
	// Play is 0 when the tune installs its own interrupt in init.
	Play      uint16
	Songs     int
	StartSong int
	// CIA is set when the start song is timed by CIA 1 and not by the video
	// frame: calling play once per raster interrupt plays it at the wrong
	// speed.
	CIA bool
	// SIDs are the addresses of the chips, $D400 first.
	SIDs []uint16
	// Skip is the number of bytes at the start of the file that are not the
	// program: the header and, when the header holds no load address, the two
	// bytes of it in the data. Size is the number of program bytes.
	Skip, Size int
	// FreeStart and FreePages are the pages the header says are free for the
	// tune to be relocated to (0, 0 when it says nothing, $FF, 0 for none).
	FreeStart, FreePages byte
	// Warnings are the oddities the parser found.
	Warnings []string
}

// Errors of Analyze. Test with errors.Is.
var (
	ErrNotSID = errors.New("music: not a PSID or RSID file")
	ErrBASIC  = errors.New("music: the tune is a BASIC program")
	ErrMUS    = errors.New("music: the tune is a Sidplayer (MUS) file")
	ErrBadSID = errors.New("music: the SID file is malformed")
	ErrTooBig = errors.New("music: the file is too big")
	ErrEmpty  = errors.New("music: the file is empty")
)

// Analyze reads a .sid file (the whole file).
func Analyze(name string, data []byte) (*Info, error) {
	if len(data) == 0 {
		return nil, ErrEmpty
	}
	if len(data) > MaxFile {
		return nil, ErrTooBig
	}
	// The kinds that are not machine code are told from the flags before the
	// parser reads their data as something else.
	if len(data) > 0x77 && (string(data[:4]) == "PSID" || string(data[:4]) == "RSID") && data[5] >= 2 {
		flags := uint16(data[0x76])<<8 | uint16(data[0x77])
		switch {
		case flags&1 != 0:
			return nil, ErrMUS
		case flags&2 != 0 && data[0] == 'R':
			return nil, ErrBASIC
		}
	}
	t, err := sid.Parse(data)
	switch {
	case errors.Is(err, sid.ErrNotSID):
		return nil, ErrNotSID
	case err != nil:
		return nil, fmt.Errorf("%w: %v", ErrBadSID, err)
	}
	if t.BASIC {
		return nil, ErrBASIC
	}
	if t.MUS {
		return nil, ErrMUS
	}
	skip := int(data[6])<<8 | int(data[7])
	if int(data[8])<<8|int(data[9]) == 0 {
		skip += 2 // the load address is the first two bytes of the data
	}
	in := &Info{
		Name:   path.Base(strings.ReplaceAll(name, `\`, "/")),
		Format: t.Format.String(),
		Title:  t.Title, Author: t.Author, Released: t.Released,
		Load: uint32(t.LoadAddr), End: t.EndAddr(),
		Init: t.InitAddr, Play: t.PlayAddr,
		Songs: t.Songs, StartSong: t.StartSong,
		CIA:  t.SongSpeed(t.StartSong) == sid.SpeedCIA && t.Format == sid.FormatPSID,
		Skip: skip, Size: len(t.Data),
		FreeStart: t.StartPage, FreePages: t.PageLength,
		Warnings: append([]string(nil), t.Warnings...),
	}
	in.SIDs = append(in.SIDs, 0xD400)
	in.SIDs = append(in.SIDs, t.ExtraSIDs...)
	return in, nil
}

// Read reads and analyses a file from disk (at most MaxFile bytes).
func Read(file string) (*Info, error) {
	f, err := fsutil.OpenRegular(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if err != nil {
		return nil, err
	}
	return Analyze(file, b)
}

// Pages is the number of memory pages the tune occupies.
func (i *Info) Pages() int {
	if i.End <= i.Load {
		return 0
	}
	return int((i.End-1)>>8-i.Load>>8) + 1
}

// Segment is the tune as an entry of the memory map.
func (i *Info) Segment() memmap.Segment {
	return memmap.Segment{Name: i.Name, Kind: memmap.KindMusic, Start: i.Load, End: i.End, Tune: true, Init: i.Init, Play: i.Play}
}
