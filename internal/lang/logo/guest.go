package logo

import (
	"strings"
	"time"

	"pagezero/internal/disk"
	"pagezero/internal/guest"
)

// Guest is Commodore 64 Logo (Terrapin, 1983) as a language that runs inside
// the emulator. Its interpreter is the Language Disk (images.logo), attached
// read only to unit 8; the IDE types LOAD"LOGO",8 and RUN, waits for the
// banner "WELCOME TO LOGO!" and types SETDISK 9 and READ "NAME. The built disk,
// on unit 9, holds the sources as the files Logo's own SAVE writes: PRG files
// named NAME.LOGO whose first two bytes are $00 $20 and whose text is PETSCII
// with one $0D to a line (measured with a real Language Disk, see the manual).
// READ runs a variable STARTUP when a source makes one.
var Guest = guest.Spec{
	ID:        "logo",
	Name:      "C64 Logo",
	Image:     "logo",
	Exts:      []string{".lgo", ".logo"},
	Encode:    Encode,
	Type:      disk.PRG,
	DiskExt:   ".logo",
	ImageDisk: true,
	Boot:      []guest.Step{{Ready: "ready.", Keys: "LOAD\"LOGO\",8\nRUN\n", Timeout: 15 * time.Second}},
	Ready:     "welcome to logo",
	Timeout:   4 * time.Minute,
	TypedKeys: typedKeys,
	StartLast: true,
}

// maxName is the longest source name: Logo adds ".LOGO" to a file name of at
// most 16 characters.
const maxName = 11

// typedKeys makes the keys: SETDISK 9 (the built disk), READ "NAME for every
// source in order, then the start command.
func typedKeys(srcs []guest.Source, start string) (string, []string) {
	var b strings.Builder
	var probs []string
	b.WriteString("SETDISK 9\n")
	for _, s := range srcs {
		n := strings.ToUpper(guest.DiskName(s.Path))
		if len(n) > maxName {
			probs = append(probs, s.Path+": the file name is over 11 characters (Logo adds .LOGO)")
		}
		b.WriteString("READ \"" + n + "\n")
	}
	if start != "" {
		b.WriteString(strings.ToUpper(start) + "\n")
	}
	return b.String(), probs
}

// LoadAddress is the two bytes in front of the text of a Logo file; Logo's
// SAVE writes them and READ skips them.
var LoadAddress = [2]byte{0x00, 0x20}

// Encode converts a source text to the contents of a Logo file: the two byte
// header, then PETSCII text. Letters become upper case (the unshifted
// letters, $41-$5A, as SAVE writes them), LF, CRLF and CR become $0D, tabs
// become spaces, and a character outside ASCII becomes "?"; bad counts them.
func Encode(src []byte) (out []byte, bad int) {
	out = make([]byte, 0, len(src)+3)
	out = append(out, LoadAddress[:]...)
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\r':
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			out = append(out, 0x0D)
		case c == '\n':
			out = append(out, 0x0D)
		case c >= 'a' && c <= 'z':
			out = append(out, c-'a'+0x41)
		case c == '\t' || c < 0x20 || c == 0x7F:
			out = append(out, ' ')
		case c >= 0x80:
			for i+1 < len(src) && src[i+1]&0xC0 == 0x80 {
				i++
			}
			out = append(out, '?')
			bad++
		default:
			out = append(out, c)
		}
	}
	if n := len(out); n > 2 && out[n-1] != 0x0D {
		out = append(out, 0x0D)
	}
	return out, bad
}
