package forth

import (
	"pagezero/internal/disk"
	"pagezero/internal/guest"
)

// Guest is durexForth as a language that runs inside the emulator. Source
// files go on the disk as PRG files (what durexForth's own disk holds: it
// skips the two byte load address, so that a fast loader can load them), in
// the encoding of Encode. The IDE starts VICE with the cartridge named by
// images.durexforth, attaches the disk as unit 8 and types "include main".
var Guest = guest.Spec{
	ID:          "forth",
	Name:        "durexForth",
	Image:       "durexforth",
	Exts:        []string{".fs", ".fth", ".4th"},
	Encode:      Encode,
	Type:        disk.PRG,
	Ready:       "durexforth",
	Command:     "include",
	StartLoader: "pzstart",
	WrapperText: func(main, start string) string {
		return "include " + main + "\n" + start + "\n"
	},
}

// ValidStartWord reports whether s can be typed as the one word that starts
// the program: 1 to 31 printable ASCII characters, no blanks.
func ValidStartWord(s string) bool {
	if s == "" || len(s) > 31 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] >= 0x7F {
			return false
		}
	}
	return true
}
