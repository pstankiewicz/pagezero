// Package disk writes and reads Commodore 1541 disk images (.d64) without
// c1541.
//
// The writer lays out a disk the way the 1541 DOS does: the BAM and the disk
// header on track 18 sector 0, the directory on track 18 from sector 1 with
// interleave 3, file data in chains of 254-byte blocks with interleave 10
// (files start next to the directory track and spread outwards). Images have
// 35 tracks (174848 bytes) or 40 tracks (196608 bytes); the BAM entries of
// tracks 36-40 are kept at offset $C0 of the BAM sector (the SpeedDOS
// convention).
//
// Names are written in PETSCII: lower case ASCII letters become the
// unshifted PETSCII letters ($41-$5A, shown as capitals on the C64) and upper
// case ASCII letters the shifted ones ($C1-$DA), like c1541 does.
//
// The reader is for tests and for showing a directory. It validates
// everything: image sizes, track and sector numbers, chain loops, directory
// length. It never follows a chain longer than the disk.
package disk

import (
	"errors"
	"fmt"
	"strings"
)

// Image sizes in bytes.
const (
	Size35 = 683 * 256
	Size40 = 768 * 256
)

// Tracks supported by Options.Tracks.
const (
	Tracks35 = 35
	Tracks40 = 40
)

// Limits of the format.
const (
	MaxEntries   = 144 // 18 directory sectors of 8 entries
	MaxNameLen   = 16
	MaxIDLen     = 2
	dirTrack     = 18
	blockPayload = 254
	fileInter    = 10
	dirInter     = 3
	bamExtOffset = 0xC0
)

// Errors of the writer.
var (
	ErrDiskFull   = errors.New("disk is full")
	ErrDirFull    = errors.New("directory is full")
	ErrBadTracks  = errors.New("tracks must be 35 or 40")
	ErrDuplicate  = errors.New("duplicate file name")
	ErrEmptyName  = errors.New("name is empty")
	ErrNameChar   = errors.New("file name: LOAD cannot use , * ? : in a name")
	ErrNameLength = errors.New("name is longer than 16 characters")
	ErrIDLength   = errors.New("disk ID: must be two characters")
)

// FileType is the type of a directory entry.
type FileType byte

// File types.
const (
	DEL FileType = 0
	SEQ FileType = 1
	PRG FileType = 2
	USR FileType = 3
	REL FileType = 4 // read only
	CBM FileType = 5 // 1581 partition (a sub-directory), read only
)

var typeNames = [...]string{"del", "seq", "prg", "usr", "rel", "cbm"}

func (t FileType) String() string {
	if int(t) < len(typeNames) {
		return typeNames[t]
	}
	return fmt.Sprintf("?%d", byte(t))
}

// ParseType reads "prg", "seq", "usr" or "del" (any case).
func ParseType(s string) (FileType, bool) {
	switch strings.ToLower(s) {
	case "prg":
		return PRG, true
	case "seq":
		return SEQ, true
	case "usr":
		return USR, true
	case "del":
		return DEL, true
	}
	return 0, false
}

// SectorsPerTrack returns the number of sectors on a track (1-40), 0 when out
// of range.
func SectorsPerTrack(track int) int {
	switch {
	case track < 1 || track > 40:
		return 0
	case track <= 17:
		return 21
	case track <= 24:
		return 19
	case track <= 30:
		return 18
	}
	return 17
}

// trackStart[t] is the index of the first sector of track t (1-41).
var trackStart = func() (s [42]int) {
	for t := 2; t <= 41; t++ {
		s[t] = s[t-1] + SectorsPerTrack(t-1)
	}
	return
}()

func sectorOffset(track, sector int) int { return (trackStart[track] + sector) * 256 }

// PETSCII converts an ASCII name to PETSCII. max is the longest allowed
// result; forbidden lists characters that are refused (besides everything
// that has no PETSCII twin).
func PETSCII(s string, max int, forbidden string) ([]byte, error) {
	if s == "" {
		return nil, ErrEmptyName
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(forbidden, c) >= 0 {
			return nil, &charError{kind: charForbidden, c: c}
		}
		switch {
		case c >= 'a' && c <= 'z':
			out = append(out, c-0x20)
		case c >= 'A' && c <= 'Z':
			out = append(out, c+0x80)
		case c >= 0x20 && c <= 0x5D || c == '_' || c == '^':
			// space, digits, punctuation, '[' and ']'; '^' and '_' are the
			// arrow glyphs
			out = append(out, c)
		case c >= 0x80:
			return nil, &charError{kind: charNonASCII, c: c}
		default:
			return nil, &charError{kind: charNoPETSCII, c: c}
		}
		if len(out) > max {
			return nil, ErrNameLength
		}
	}
	return out, nil
}

// fileForbidden is what a file name cannot contain (the DOS wildcards and
// separators).
const fileForbidden = `"*?:,`

// FileName converts a file name; see PETSCII.
func FileName(s string) ([]byte, error) { return PETSCII(s, MaxNameLen, fileForbidden) }

// DiskName converts a disk name.
func DiskName(s string) ([]byte, error) { return PETSCII(s, MaxNameLen, `"`) }

// DiskID converts a disk ID of one or two characters.
func DiskID(s string) ([]byte, error) { return PETSCII(s, MaxIDLen, `"`) }

// ASCII turns PETSCII bytes into text the way c1541 lists them: unshifted
// letters in lower case, shifted letters in upper case, padding as a space
// and anything else that is not printable as '?'.
func ASCII(p []byte) string {
	var sb strings.Builder
	for _, c := range p {
		switch {
		case c == 0xA0:
			sb.WriteByte(' ')
		case c >= 0x41 && c <= 0x5A:
			sb.WriteByte(c + 0x20)
		case c >= 0xC1 && c <= 0xDA:
			sb.WriteByte(c - 0x80)
		case c >= 0x20 && c <= 0x5D || c == '_' || c == '^':
			sb.WriteByte(c)
		default:
			sb.WriteByte('?')
		}
	}
	return sb.String()
}
