package disk

import (
	"errors"
	"fmt"
	"strings"

	"pagezero/internal/fsutil"
)

// Entry is one directory entry read from an image.
type Entry struct {
	Name   []byte // PETSCII, without the $A0 padding
	Type   FileType
	Closed bool
	Locked bool
	Track  int
	Sector int
	Blocks int // as the directory says
	Data   []byte
	Index  int // position in the directory (Image.Entries)
	// Size is the length of the data in bytes where the container knows it
	// (.t64, .tap). Note is set on entries that cannot be exported (a tape
	// block of an unknown format, a memory snapshot): NoteUnknown,
	// NoteSnapshot or NoteOutside. Damaged marks a tape file whose checksum
	// failed. At is the position on a tape in seconds.
	Size    int
	Note    string
	Damaged bool
	At      int
}

// Notes of entries that are not files.
const (
	NoteUnknown  = "unknown"  // a tape block that is not a KERNAL file (a turbo loader, ...)
	NoteSnapshot = "snapshot" // a memory snapshot in a .t64
	NoteOutside  = "outside"  // a .t64 entry whose data is not in the file
)

// ASCIIName is the name as c1541 lists it.
func (e Entry) ASCIIName() string { return ASCII(e.Name) }

// Disk is a parsed image.
type Disk struct {
	Format  Format
	Tracks  int
	Name    []byte // PETSCII, without padding
	ID      []byte
	DOSType []byte
	Entries []Entry
	// FreeBlocks counts the free sectors of the BAM, track 18 excluded.
	FreeBlocks int
}

// Read parses a .d64 image of 35 or 40 tracks (or a .d71 or .d81), with or without the trailing
// error bytes. It checks sizes, sector links and chains; a damaged image is an
// error, never a panic.
func Read(img []byte) (*Disk, error) {
	if f, _, _, ok := detect(len(img)); ok && f != D64 {
		return readImage(img)
	}
	var tracks int
	switch len(img) {
	case Size35, Size35 + 683:
		tracks = Tracks35
	case Size40, Size40 + 768:
		tracks = Tracks40
	default:
		return nil, fmt.Errorf("disk: %d bytes is not a .d64 image size", len(img))
	}
	sector := func(t, s int) ([]byte, error) {
		if t < 1 || t > tracks || s < 0 || s >= SectorsPerTrack(t) {
			return nil, fmt.Errorf("disk: bad sector link %d/%d", t, s)
		}
		o := sectorOffset(t, s)
		return img[o : o+256], nil
	}
	bam, err := sector(dirTrack, 0)
	if err != nil {
		return nil, err
	}
	d := &Disk{Format: D64, Tracks: tracks}
	d.Name = trimPad(bam[0x90:0xA0])
	d.ID = trimPad(bam[0xA2:0xA4])
	d.DOSType = trimPad(bam[0xA5:0xA7])
	for t := 1; t <= tracks; t++ {
		off := 4 + (t-1)*4
		if t > 35 {
			off = bamExtOffset + (t-36)*4
		}
		if t != dirTrack {
			d.FreeBlocks += int(bam[off])
		}
	}

	ts := [2]int{int(bam[0]), int(bam[1])}
	seen := map[[2]int]bool{}
	for ts[0] != 0 {
		if len(seen) >= 18+1 || seen[ts] || ts[0] != dirTrack {
			return nil, errors.New("disk: damaged directory chain")
		}
		seen[ts] = true
		sec, err := sector(ts[0], ts[1])
		if err != nil {
			return nil, err
		}
		for e := 0; e < 8; e++ {
			raw := sec[e*32 : e*32+32]
			typ := raw[2]
			if typ == 0 {
				continue // scratched or unused
			}
			if len(d.Entries) >= MaxEntries {
				return nil, errors.New("disk: too many directory entries")
			}
			ent := Entry{
				Name: trimPad(raw[5:21]), Type: FileType(typ & 7), Closed: typ&0x80 != 0, Locked: typ&0x40 != 0,
				Track: int(raw[3]), Sector: int(raw[4]), Blocks: int(raw[30]) | int(raw[31])<<8,
			}
			if ent.Closed && ent.Type <= REL {
				if ent.Data, err = readChain(sector, ent.Track, ent.Sector, tracks); err != nil {
					return nil, fmt.Errorf("disk: file %q: %w", ent.ASCIIName(), err)
				}
			}
			d.Entries = append(d.Entries, ent)
		}
		ts = [2]int{int(sec[0]), int(sec[1])}
	}
	return d, nil
}

func readChain(sector func(t, s int) ([]byte, error), t, s, tracks int) ([]byte, error) {
	var out []byte
	seen := map[[2]int]bool{}
	for {
		if seen[[2]int{t, s}] {
			return nil, errors.New("sector chain loops")
		}
		seen[[2]int{t, s}] = true
		sec, err := sector(t, s)
		if err != nil {
			return nil, err
		}
		if sec[0] == 0 {
			last := int(sec[1])
			if last < 1 {
				return nil, errors.New("bad length in the last sector")
			}
			return append(out, sec[2:last+1]...), nil
		}
		out = append(out, sec[2:]...)
		t, s = int(sec[0]), int(sec[1])
	}
}

func trimPad(b []byte) []byte {
	n := len(b)
	for n > 0 && b[n-1] == 0xA0 {
		n--
	}
	return append([]byte(nil), b[:n]...)
}

// Listing renders the directory like c1541's "list" does: a header line, one
// line per file and the free blocks. Names use ASCII.
func (d *Disk) Listing() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "0 %q %s %s\n", ASCII(pad16(d.Name)), ASCII(d.ID), ASCII(d.DOSType))
	for _, e := range d.Entries {
		fmt.Fprintf(&sb, "%-4d %-18q %s\n", e.Blocks, ASCII(e.Name), e.Type)
	}
	fmt.Fprintf(&sb, "%d blocks free.\n", d.FreeBlocks)
	return sb.String()
}

func pad16(b []byte) []byte {
	out := append([]byte(nil), b...)
	for len(out) < MaxNameLen {
		out = append(out, 0xA0)
	}
	return out
}

// readImage reads a .d71 or .d81 completely: every file chain is followed.
func readImage(img []byte) (*Disk, error) {
	im, err := Open(img)
	if err != nil {
		return nil, err
	}
	ents, err := im.Entries()
	if err != nil {
		return nil, err
	}
	d := &Disk{Format: im.Format(), Tracks: im.Tracks(), Name: im.Name(), ID: im.ID(), DOSType: im.DOSType(), FreeBlocks: im.FreeBlocks()}
	for _, e := range ents {
		if e.Closed && e.Type <= REL && !e.IsSeparator() {
			if e.Data, err = im.readEntry(e); err != nil {
				return nil, fmt.Errorf("disk: file %q: %w", e.ASCIIName(), err)
			}
		}
		d.Entries = append(d.Entries, e)
	}
	return d, nil
}

// ErrNoProgram is returned by FirstProgram for an image with no closed PRG
// file.
var ErrNoProgram = errors.New("disk: the image has no program file")

// FirstProgram returns the first closed PRG file of the directory (the one
// LOAD"*",8,1 loads): its name (PETSCII) and its data (load address
// included).
func (im *Image) FirstProgram() (name, prg []byte, err error) {
	ents, _ := im.Entries()
	for _, e := range ents {
		if e.Type != PRG || !e.Closed || e.Track == 0 {
			continue
		}
		data, err := im.ReadFile(e.Index)
		if err != nil {
			return nil, nil, err
		}
		return e.Name, data, nil
	}
	return nil, nil, ErrNoProgram
}

// MaxImageFile caps the disk image file ReadProgram reads (a D81 is 819200
// bytes with its error table).
const MaxImageFile = 1 << 20

// maxProgram is the longest PRG file the C64 can hold (64 KiB and the load
// address).
const maxProgram = 0x10000 + 2

// ReadProgram reads a D64, D71 or D81 file and returns its bytes and its
// first PRG.
func ReadProgram(path string) (image, prg []byte, err error) {
	image, _, prg, err = ReadFirstProgram(path)
	return image, prg, err
}

// ReadFirstProgram is ReadProgram that also gives the first PRG's name
// (PETSCII, as in the directory).
func ReadFirstProgram(path string) (image, name, prg []byte, err error) {
	image, err = fsutil.ReadCapped(path, MaxImageFile)
	if err != nil {
		return nil, nil, nil, err
	}
	im, err := Open(image)
	if err != nil {
		return nil, nil, nil, err
	}
	name, prg, err = im.FirstProgram()
	if err != nil {
		return nil, nil, nil, err
	}
	if len(prg) > maxProgram {
		return nil, nil, nil, fmt.Errorf("disk: the first program is longer than %d bytes", maxProgram)
	}
	return image, name, prg, nil
}
