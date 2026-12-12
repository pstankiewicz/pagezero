package comal

import (
	"errors"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
)

// Guest is COMAL 80 as a language that runs inside the emulator. Source
// files are numbered (Number) and go on the disk as sequential files, the
// kind of file the LIST command writes. The IDE starts VICE with the
// cartridge named by images.comal80, attaches the disk as unit 8, and types
// enter "MAIN" and run once the banner ("Commodore-64 COMAL 80") shows.
var Guest = guest.Spec{
	ID:      "comal",
	Name:    "COMAL 80",
	Image:   "comal80",
	Exts:    []string{".cml"},
	Prepare: prepare,
	Encode:  Encode,
	Type:    disk.SEQ,
	Ready:   "comal 80",
	Command: "enter",
	Quote:   true,
	After:   "run",
}

func prepare(src []byte) ([]byte, *guest.PrepareError) {
	n, err := Number(src)
	if err != nil {
		var ne *NumberError
		if errors.As(err, &ne) {
			return nil, &guest.PrepareError{Key: ne.Key, Arg: ne.Arg, Line: ne.Src + 1, Msg: ne.Msg}
		}
		return nil, &guest.PrepareError{Key: "bld_cml_number", Msg: err.Error()}
	}
	return n.Text, nil
}
