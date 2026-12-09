package disk

import (
	"errors"
	"fmt"

	"pagezero/internal/toolchain"
)

// Message IDs of the problems of the writer, for Problem.
const (
	KeyTracks     = "disk_tracks"
	KeyTracksFix  = "disk_tracks_fixed"
	KeyNameEmpty  = "disk_name_empty"
	KeyNameLong   = "disk_name_long"
	KeyIDLength   = "disk_id_length"
	KeyForbidden  = "disk_char_forbidden"
	KeyNonASCII   = "disk_char_non_ascii"
	KeyNoPETSCII  = "disk_char_no_petscii"
	KeyDiskFull   = "disk_full"
	KeyDirFull    = "disk_dir_full"
	KeyDuplicate  = "disk_duplicate"
	KeyOtherProbl = "disk_other"
	KeyTapeName   = "disk_tape_name_long"
	KeyTapeNoData = "disk_tape_no_data"
	KeyTapeNoPRG  = "disk_tape_not_prg"
	KeyTapeLarge  = "disk_tape_too_large"
	KeyTapeFull   = "disk_tape_full"
	KeyTapeBig    = "disk_tape_big"
	KeyTapePRG    = "disk_tape_prg_only"
)

type charKind int

const (
	charForbidden charKind = iota
	charNonASCII
	charNoPETSCII
)

// charError is a character a PETSCII name cannot hold.
type charError struct {
	kind charKind
	c    byte
}

func (e *charError) Error() string {
	switch e.kind {
	case charForbidden:
		return fmt.Sprintf("character %q is not allowed", e.c)
	case charNonASCII:
		return "only ASCII characters are supported in names"
	}
	return fmt.Sprintf("character %q has no PETSCII equivalent", e.c)
}

// nameError is a problem of the file with a name; msg is its English text.
type nameError struct {
	name, msg string
	err       error
}

func (e *nameError) Error() string { return e.msg }
func (e *nameError) Unwrap() error { return e.err }

// Problem words an error of the writer as a keyed error (message ID, the one
// value of the message, the English text) for the UI to translate. An error
// it does not know keeps its English text under KeyOtherProbl.
func Problem(err error) *toolchain.Keyed {
	arg := ""
	var ne *nameError
	if errors.As(err, &ne) {
		arg = ne.name
	}
	var ce *charError
	switch {
	case errors.As(err, &ce):
		switch ce.kind {
		case charForbidden:
			return &toolchain.Keyed{Key: KeyForbidden, Arg: fmt.Sprintf("%q", ce.c), Msg: err.Error()}
		case charNonASCII:
			return &toolchain.Keyed{Key: KeyNonASCII, Msg: err.Error()}
		}
		return &toolchain.Keyed{Key: KeyNoPETSCII, Arg: fmt.Sprintf("%q", ce.c), Msg: err.Error()}
	case errors.Is(err, ErrBadTracks):
		if arg != "" { // a .d71 or .d81: one track count only
			return &toolchain.Keyed{Key: KeyTracksFix, Arg: arg, Msg: err.Error()}
		}
		return &toolchain.Keyed{Key: KeyTracks, Msg: err.Error()}
	case errors.Is(err, ErrEmptyName):
		return &toolchain.Keyed{Key: KeyNameEmpty, Arg: arg, Msg: err.Error()}
	case errors.Is(err, ErrNameLength):
		return &toolchain.Keyed{Key: KeyNameLong, Arg: arg, Msg: err.Error()}
	case errors.Is(err, ErrIDLength):
		return &toolchain.Keyed{Key: KeyIDLength, Msg: err.Error()}
	case errors.Is(err, ErrDiskFull):
		return &toolchain.Keyed{Key: KeyDiskFull, Arg: arg, Msg: err.Error()}
	case errors.Is(err, ErrDirFull):
		return &toolchain.Keyed{Key: KeyDirFull, Msg: err.Error()}
	case errors.Is(err, ErrTapeName):
		return &toolchain.Keyed{Key: KeyTapeName, Msg: err.Error()}
	case errors.Is(err, ErrTapePRGOnly):
		return &toolchain.Keyed{Key: KeyTapePRG, Msg: err.Error()}
	case errors.Is(err, ErrNoData):
		return &toolchain.Keyed{Key: KeyTapeNoData, Msg: err.Error()}
	case errors.Is(err, ErrNotAPRG):
		return &toolchain.Keyed{Key: KeyTapeNoPRG, Msg: err.Error()}
	case errors.Is(err, ErrTooLarge):
		return &toolchain.Keyed{Key: KeyTapeLarge, Msg: err.Error()}
	case errors.Is(err, ErrTapeFull), errors.Is(err, ErrTapFiles):
		return &toolchain.Keyed{Key: KeyTapeFull, Msg: err.Error()}
	case errors.Is(err, ErrTapeLarge), errors.Is(err, ErrTapLarge):
		return &toolchain.Keyed{Key: KeyTapeBig, Msg: err.Error()}
	case errors.Is(err, ErrDuplicate):
		return &toolchain.Keyed{Key: KeyDuplicate, Arg: arg, Msg: err.Error()}
	}
	return &toolchain.Keyed{Key: KeyOtherProbl, Arg: err.Error(), Msg: err.Error()}
}
